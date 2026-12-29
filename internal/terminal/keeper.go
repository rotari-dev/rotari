package terminal

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// pendingLimit is how much output waits for an attached reader before the
	// program is made to wait too, as a real terminal makes it.
	pendingLimit = 1 << 20
	// outputChunk is the most that one read from the terminal takes.
	outputChunk = 32 * 1024
	// exitFlush is how long output may still arrive after the shell exits. A
	// process that outlives the shell holds the terminal open, so the read
	// would otherwise never end.
	exitFlush = 200 * time.Millisecond
	// historyLimit is how many directories a group's history keeps.
	historyLimit = 20
	// commandLimit is how many commands a group's command history keeps.
	commandLimit = 200
	// dirSettle is how long a shell back at its prompt after Enter prints nothing before
	// its directory is read. The line typed is echoed before the command runs, so the
	// first output after Enter comes too soon; the prompt that follows the command is the
	// last.
	dirSettle = 150 * time.Millisecond
)

// stallLimit is how long a reader may take nothing while the program waits for it.
// After that the reader counts as gone, so a dead connection cannot hold a program
// for long.
var stallLimit = 30 * time.Second

var (
	// ErrKeeperClosed is returned by Start and Attach after Close.
	ErrKeeperClosed = errors.New("terminal keeper is closed")
	// ErrDetached is returned when using an Attachment that has ended.
	ErrDetached = errors.New("terminal attachment has ended")
	// ErrAttachedElsewhere is returned by AttachIfFree when another attachment
	// has the shell.
	ErrAttachedElsewhere = errors.New("terminal is attached elsewhere")
	// ErrNoShell is returned for a shell that is not running, which may have ended.
	ErrNoShell = errors.New("no such shell")
	// ErrTooManyShells is returned by Start at the limit on all shells.
	ErrTooManyShells = errors.New("too many shells are running")
	// ErrTooManyInGroup is returned by Start and Move at the limit on a group's shells.
	ErrTooManyInGroup = errors.New("too many shells are running in this group")
	// ErrCannotMove is returned by Move for a shell that would not take its new place's
	// variables: one started without rotari's integration, or a shell other than bash and zsh.
	ErrCannotMove = errors.New("this shell was not started with rotari's shell integration, so it cannot take another project's variables")
)

// placeVariable names, in the environment of a shell that follows moves, the file Move
// writes its new place's variables to, which rotari's prompt hook reads; placeApplied is
// the last move the hook applied, inherited by shells started inside.
const (
	placeVariable = "ROTARI_TERMINAL_PLACE"
	placeApplied  = "ROTARI_TERMINAL_PLACE_APPLIED"
)

// DetachReason says why an Attachment ended.
type DetachReason int

const (
	// DetachedByCaller means Detach was called.
	DetachedByCaller DetachReason = iota
	// TakenOver means a newer Attach replaced this one.
	TakenOver
	// ShellExited means the shell ended; Result says how.
	ShellExited
	// TooSlow means the reader took nothing for stallLimit. Attaching again
	// replays recent output.
	TooSlow
	// KeeperClosed means the Keeper was closed.
	KeeperClosed
)

// KeeperOptions says how a Keeper runs its shells.
type KeeperOptions struct {
	// Shell starts each shell; its Rows and Cols are ignored, since Start gives
	// the size.
	Shell Options
	// IdleLimit is how long shells run with nothing attached to any of them; 0 means
	// they run until ended, however long nothing is attached.
	IdleLimit time.Duration
	// RingSize is how many bytes of recent output, per shell, a new Attach replays.
	RingSize int
	// ShellLimit is how many shells may run at once.
	ShellLimit int
	// GroupLimit is how many shells of one group may run at once.
	GroupLimit int
	// Log, if set, is told when a shell starts and ends, and never what it shows.
	Log func(message string)
	// ShellIntegration starts bash and zsh so that they mark their prompts and commands
	// (see WriteIntegration), from files the Keeper writes now: in the user's cache, kept,
	// or else in a temporary directory, removed on Close.
	ShellIntegration bool
}

// StartOptions say how to start one shell.
type StartOptions struct {
	Rows, Cols uint16
	// Group is what the shell belongs to, which means nothing to the Keeper beyond
	// its numbers and limit.
	Group string
	// Dir is where it starts, instead of the Keeper's Shell.Dir.
	Dir string
	// Banner is shown before the shell's own output, and replayed with it.
	Banner string
	// Env is added to the Keeper's Shell.Env, overriding what is there.
	Env []string
	// Unset names variables of the Keeper's Shell.Env that this shell does not get.
	Unset []string
}

// ShellInfo describes a running shell.
type ShellInfo struct {
	// ID names this shell for as long as the Keeper lasts, and is never reused, so
	// that a stale reference cannot reach a later shell.
	ID string
	// Number is what a person calls it within its group: the lowest not in use when
	// it started.
	Number int
	// Name is what someone has called it, if anyone has.
	Name  string
	Group string
	// Dir is where it started.
	Dir string
	// UnseenOutput says it has printed something that no attachment has shown since one
	// last did. A shell nothing has ever shown does not count: it is only starting.
	UnseenOutput bool
	// CommandFinished says a command the shell ran ended, back at its prompt, while no
	// attachment showed it, and none has since.
	CommandFinished bool
	// Running says a command holds the shell's foreground as Shells looks, rather than
	// its prompt; false when that cannot be told.
	Running bool
	// Program is the name of the program running then, without its arguments, or "" when
	// none is or it is not known.
	Program string
	// StartedAt is when the shell started, and ActiveAt when it last printed something or
	// was typed into, or started; the time since ActiveAt is how long it has been idle.
	StartedAt, ActiveAt time.Time
	// LastCommand is how its last command ended, read from the marks it prints, or nil
	// before one has.
	LastCommand *LastCommand
	// FollowsMoves says Move can move it: it runs rotari's prompt hook, which takes the
	// new place's variables.
	FollowsMoves bool
}

// DirEntry is a directory that shells of a group have been in.
type DirEntry struct {
	Dir string
	// EnteredAt is when one of them last went there.
	EnteredAt time.Time
}

// CommandEntry is a command that a shell of a group ran and that ended.
type CommandEntry struct {
	Command string
	// Exit is its exit status, or nil when the shell gave none.
	Exit               *int
	StartedAt, EndedAt time.Time
}

// Keeper holds shells, which outlive the attachments that show them: callers come
// and go, and each new one sees recent output. A shell with nothing attached sends
// its output only to its ring, so a program never waits. An attached reader that falls
// behind makes the program wait, so it misses nothing, unless it stalls.
//
// A person watches one shell at a time, so a shell with nothing attached says nothing
// about whether anyone is there. The idle limit therefore applies to them together: it
// runs only while nothing is attached to any shell, restarts on KeepAlive, and then ends
// them all.
type Keeper struct {
	options KeeperOptions
	// temporaryIntegration is the shell integration's directory when it is a temporary
	// one, which Close removes.
	temporaryIntegration string
	// placeDir holds each moved shell's place file, private to the user, and is removed
	// on Close; empty without the integration.
	placeDir string

	mu     sync.Mutex
	closed bool
	lastID int
	shells []*keptShell // By group, and within one in the order someone arranged.
	// history is each group's directories, newest first; see History.
	history map[string][]DirEntry
	// commands is each group's ended commands, newest first; see Commands.
	commands   map[string][]CommandEntry
	idleTimer  *time.Timer
	idleSerial int
}

type keptShell struct {
	info     ShellInfo
	session  *Session
	ring     outputRing
	marks    commandMarks
	attached *Attachment
	// shown says something has attached before, so a program may be running that
	// needs to redraw.
	shown bool
	// busy says a command held the terminal's foreground when last looked: as an
	// attachment ended, and as output arrived.
	busy     bool
	finished chan struct{}
	// dirPending says Enter was typed, or the shell started, and a cd may still follow,
	// so its directory is read whenever its output pauses at its prompt. dirRead says it
	// has been read since; typing then ends dirPending, but one read does not, since a
	// shell yet to run its cd also looks as if at its prompt. dirSerial counts the
	// Enters, so that a read begun before another does not count for it. dirDue says
	// output came that no read has followed. dir is the directory last read, and
	// dirTimer waits for the prompt to settle.
	dirPending bool
	dirRead    bool
	dirDue     bool
	dirSerial  int
	dir        string
	dirTimer   *time.Timer
	// placeFile is where Move writes this shell's new place, empty for a shell that does
	// not follow moves; placeSerial numbers those writes.
	placeFile   string
	placeSerial int
}

// NewKeeper returns a Keeper with no shells yet.
func NewKeeper(options KeeperOptions) (*Keeper, error) {
	if options.IdleLimit < 0 {
		return nil, errors.New("terminal idle limit must not be negative")
	}
	if options.RingSize <= 0 {
		return nil, errors.New("terminal output ring size must be above zero")
	}
	if options.ShellLimit <= 0 {
		return nil, errors.New("terminal shell limit must be above zero")
	}
	if options.GroupLimit <= 0 {
		return nil, errors.New("terminal group limit must be above zero")
	}
	temporary := ""
	if options.ShellIntegration {
		dir, lasting, note, err := WriteIntegration()
		if err != nil {
			return nil, err
		}
		if !lasting {
			temporary = dir
			if options.Log != nil {
				options.Log("terminal: the shell integration's files are in a temporary directory, which shells started inside the panel's shells lose when the server stops: " + note)
			}
		}
		options.Shell.Integration = dir
	}
	keeper := &Keeper{options: options, temporaryIntegration: temporary}
	if options.ShellIntegration {
		dir, err := os.MkdirTemp("", "rotari-terminal-places-")
		if err != nil {
			if temporary != "" {
				_ = os.RemoveAll(temporary)
			}
			return nil, fmt.Errorf("make the directory for moved shells' places: %w", err)
		}
		keeper.placeDir = dir
	}
	return keeper, nil
}

// Start starts a shell at the given size. A shell nobody attaches to falls under the
// idle limit, which starting one restarts.
func (keeper *Keeper) Start(start StartOptions) (ShellInfo, error) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.closed {
		return ShellInfo{}, ErrKeeperClosed
	}
	if len(keeper.shells) >= keeper.options.ShellLimit {
		return ShellInfo{}, ErrTooManyShells
	}
	inGroup := 0
	for _, shell := range keeper.shells {
		if shell.info.Group == start.Group {
			inGroup++
		}
	}
	if inGroup >= keeper.options.GroupLimit {
		return ShellInfo{}, ErrTooManyInGroup
	}
	options := keeper.options.Shell
	options.Rows, options.Cols = start.Rows, start.Cols
	if start.Dir != "" {
		options.Dir = start.Dir
	}
	// A place file inherited from a shell the server was started in is that shell's.
	options.Env = slices.DeleteFunc(slices.Clone(options.Env), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(start.Unset, name) || name == placeVariable || name == placeApplied
	})
	options.Env = append(options.Env, start.Env...)
	id := strconv.Itoa(keeper.lastID + 1)
	placeFile := ""
	if keeper.placeDir != "" && withIntegration(options) {
		placeFile = filepath.Join(keeper.placeDir, id)
		options.Env = append(options.Env, placeVariable+"="+placeFile)
	}
	session, err := Start(options)
	if err != nil {
		return ShellInfo{}, err
	}
	now := time.Now()
	keeper.lastID++
	used := make(map[int]bool)
	for _, shell := range keeper.shells {
		if shell.info.Group == start.Group {
			used[shell.info.Number] = true
		}
	}
	number := 1
	for used[number] {
		number++
	}
	shell := &keptShell{
		info:      ShellInfo{ID: id, Number: number, Group: start.Group, Dir: options.Dir, StartedAt: now, ActiveAt: now, FollowsMoves: placeFile != ""},
		session:   session,
		ring:      outputRing{limit: keeper.options.RingSize},
		finished:  make(chan struct{}),
		placeFile: placeFile,
	}
	// Where the shell starts counts at once, since a line typed before its first prompt
	// settles would move it first. The kernel names a directory without its symbolic
	// links, so this does too; if it cannot, the first prompt says.
	if dir, err := startDir(options.Dir); err == nil {
		keeper.enterDir(shell, dir)
	} else {
		shell.dirPending = true
	}
	shell.ring.write([]byte(start.Banner))
	// A new shell goes after the others of its group.
	keeper.shells = append(keeper.shells, shell)
	slices.SortStableFunc(keeper.shells, func(a, b *keptShell) int { return cmp.Compare(a.info.Group, b.info.Group) })
	keeper.log("terminal: shell started")
	go keeper.pump(shell)
	keeper.stopIdleTimer()
	keeper.armIdleTimer()
	return shell.info, nil
}

// Shells lists the running shells, by group, and within one in the order arranged.
func (keeper *Keeper) Shells() []ShellInfo {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	infos := make([]ShellInfo, 0, len(keeper.shells))
	for _, shell := range keeper.shells {
		info := shell.info
		info.Running, info.Program, _ = shell.session.running()
		infos = append(infos, info)
	}
	return infos
}

// Limits are how many shells may run at once, and how many of one group.
func (keeper *Keeper) Limits() (shells, inGroup int) {
	return keeper.options.ShellLimit, keeper.options.GroupLimit
}

// DefaultDir is where a shell starts unless told otherwise.
func (keeper *Keeper) DefaultDir() string {
	return keeper.options.Shell.Dir
}

func (keeper *Keeper) find(id string) *keptShell {
	for _, shell := range keeper.shells {
		if shell.info.ID == id {
			return shell
		}
	}
	return nil
}

// Attach shows the shell at the given size, and ends any earlier Attachment to it
// with TakenOver. Next begins with the replay of recent output. A program already
// running is made to redraw itself.
func (keeper *Keeper) Attach(id string, rows, cols uint16) (*Attachment, error) {
	return keeper.attach(id, rows, cols, true)
}

// AttachIfFree is Attach that leaves another attachment alone and returns
// ErrAttachedElsewhere instead. It is for reconnecting by itself, which must not
// take the shell from whoever is using it.
func (keeper *Keeper) AttachIfFree(id string, rows, cols uint16) (*Attachment, error) {
	return keeper.attach(id, rows, cols, false)
}

func (keeper *Keeper) attach(id string, rows, cols uint16, takeOver bool) (*Attachment, error) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.closed {
		return nil, ErrKeeperClosed
	}
	shell := keeper.find(id)
	if shell == nil {
		return nil, ErrNoShell
	}
	if shell.attached != nil && !takeOver {
		return nil, ErrAttachedElsewhere
	}
	resize := redraw
	if !shell.shown {
		// A shell still starting has nothing to redraw, and telling it would have
		// some shells print their prompt twice.
		resize = (*Session).Resize
	}
	if err := resize(shell.session, rows, cols); err != nil {
		return nil, err
	}
	shell.shown = true
	shell.info.UnseenOutput = false
	shell.info.CommandFinished = false
	keeper.stopIdleTimer()
	if shell.attached != nil {
		shell.detach(TakenOver)
	}
	replay := shell.ring.contents()
	attachment := &Attachment{
		keeper:   keeper,
		shell:    shell,
		pending:  replay,
		replayed: max(0, len(replay)-shell.ring.untaken),
		wake:     make(chan struct{}, 1),
		room:     make(chan struct{}, 1),
		ended:    make(chan struct{}),
	}
	shell.attached = attachment
	return attachment, nil
}

// redraw sets the size and tells the program even when the size is unchanged: the
// system only signals a change, and replayed output alone may not restore a
// full-screen program. What changes for a moment is the width in pixels, which is
// otherwise left unset, and not the rows or columns: Readline, in Bash's prompt, sets
// again the size it has just read, so columns changed for a moment could come back
// and stay.
func redraw(session *Session, rows, cols uint16) error {
	if err := session.resize(rows, cols, cols); err != nil {
		return err
	}
	return session.resize(rows, cols, 0)
}

// pump reads the terminal for as long as it can, and then records the shell's end.
func (keeper *Keeper) pump(shell *keptShell) {
	readEnded := make(chan struct{})
	go func() {
		defer close(readEnded)
		buffer := make([]byte, outputChunk)
		for {
			count, err := shell.session.Read(buffer)
			if count > 0 {
				keeper.deliver(shell, buffer[:count])
			}
			if err != nil {
				return
			}
		}
	}()
	<-shell.session.Done()
	select {
	case <-readEnded:
	case <-time.After(exitFlush):
	}
	shell.session.Close()
	<-readEnded
	keeper.finish(shell)
}

// deliver records output and passes it to the attached reader, waiting while that
// reader is behind. Only this shell's goroutine adds its output, so a program waits
// only as long as it does.
func (keeper *Keeper) deliver(shell *keptShell, output []byte) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	shell.ring.write(output)
	shell.info.ActiveAt = time.Now()
	attachment := shell.attached
	if ended := shell.marks.read(output, shell.info.ActiveAt); len(ended) > 0 {
		keeper.recordCommands(shell.info.Group, ended)
		last := ended[len(ended)-1]
		shell.info.LastCommand = &last
		// A marked command's end is a command's end, whatever the foreground said.
		if attachment == nil {
			shell.info.CommandFinished = true
		}
	}
	busy, err := shell.session.busy()
	if attachment == nil {
		shell.info.UnseenOutput = shell.info.UnseenOutput || shell.shown
		// The shell prints its prompt once a command ends, so output that finds it back
		// in the foreground after a command is that command's end.
		if err == nil && shell.busy && !busy {
			shell.info.CommandFinished = true
		}
	}
	if err == nil {
		shell.busy = busy
		if shell.dirPending && !busy {
			keeper.settleDir(shell)
		}
	}
	if attachment == nil {
		return
	}
	attachment.pending = append(attachment.pending, output...)
	signal(attachment.wake)
	if len(attachment.pending) < pendingLimit {
		return
	}
	stall := time.NewTimer(stallLimit)
	defer stall.Stop()
	for shell.attached == attachment && len(attachment.pending) >= pendingLimit {
		keeper.mu.Unlock()
		select {
		case <-attachment.room:
			keeper.mu.Lock()
			if !stall.Stop() {
				select {
				case <-stall.C:
				default:
				}
			}
			stall.Reset(stallLimit)
		case <-attachment.ended:
			keeper.mu.Lock()
		case <-stall.C:
			keeper.mu.Lock()
			if shell.attached == attachment {
				shell.detach(TooSlow)
				keeper.armIdleTimer()
			}
		}
	}
}

// signal notes an event on a channel with room for one.
func signal(events chan struct{}) {
	select {
	case events <- struct{}{}:
	default:
	}
}

// settleDir reads the shell's directory once its output has paused at its prompt; the
// caller holds mu.
func (keeper *Keeper) settleDir(shell *keptShell) {
	shell.dirDue = true
	if shell.dirTimer == nil {
		shell.dirTimer = time.AfterFunc(dirSettle, func() { keeper.readDir(shell) })
		return
	}
	shell.dirTimer.Reset(dirSettle)
}

// readDir puts the shell's directory at the front of its group's history when it has
// moved, unless it has been read since the last output. A command in the foreground leaves
// it to the prompt after it.
func (keeper *Keeper) readDir(shell *keptShell) {
	keeper.mu.Lock()
	busy, err := shell.session.busy()
	serial := shell.dirSerial
	pending := shell.dirPending && (shell.dirDue || !shell.dirRead) && err == nil && !busy && keeper.find(shell.info.ID) == shell
	shell.dirDue = false
	keeper.mu.Unlock()
	if !pending {
		return
	}
	// Outside the lock: finding it may run a program.
	dir, err := shell.session.Dir()
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.find(shell.info.ID) != shell {
		return
	}
	if err != nil {
		// Left pending, for the next prompt.
		keeper.log("terminal: cannot read a shell's directory for its group's history: " + err.Error())
		return
	}
	if shell.dirSerial == serial {
		shell.dirRead = true
	}
	keeper.enterDir(shell, dir)
}

// startDir is where a shell given dir starts, as the kernel names it.
func startDir(dir string) (string, error) {
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return "", err
		}
	}
	return filepath.EvalSymlinks(dir)
}

// enterDir puts dir at the front of the shell's group's history if the shell has moved
// there; the caller holds mu.
func (keeper *Keeper) enterDir(shell *keptShell, dir string) {
	if dir == shell.dir {
		return
	}
	shell.dir = dir
	entries := slices.DeleteFunc(keeper.history[shell.info.Group], func(entry DirEntry) bool { return entry.Dir == dir })
	entries = slices.Insert(entries, 0, DirEntry{Dir: dir, EnteredAt: time.Now()})
	if len(entries) > historyLimit {
		entries = entries[:historyLimit]
	}
	if keeper.history == nil {
		keeper.history = make(map[string][]DirEntry)
	}
	keeper.history[shell.info.Group] = entries
}

// History is the directories a group's shells have been in, newest first, each once, up
// to 20. A shell's directory counts when it is back at its prompt after Enter, and where
// it started counts too; one changed by a program in front of the shell, such as a nested
// shell or ssh, does not. A shell ending leaves the history, and EndAll forgets every
// group's. Nothing of it is kept outside memory.
func (keeper *Keeper) History(group string) []DirEntry {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	return slices.Clone(keeper.history[group])
}

// recordCommands puts commands the shell said, oldest first, at the front of its group's
// command history, newest first. The caller holds mu.
func (keeper *Keeper) recordCommands(group string, ended []LastCommand) {
	entries := keeper.commands[group]
	for _, command := range ended {
		if command.Command == "" {
			continue
		}
		entries = slices.Insert(entries, 0, CommandEntry{Command: command.Command, Exit: command.Exit, StartedAt: command.StartedAt, EndedAt: command.EndedAt})
	}
	if len(entries) > commandLimit {
		entries = entries[:commandLimit]
	}
	if keeper.commands == nil {
		keeper.commands = make(map[string][]CommandEntry)
	}
	keeper.commands[group] = entries
}

// Commands is the commands a group's shells ran and that ended, newest first, up to 200,
// as the shells' marks said them; a shell that does not mark its commands adds none.
// EndAll forgets every group's. Nothing of it is kept outside memory.
func (keeper *Keeper) Commands(group string) []CommandEntry {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	return slices.Clone(keeper.commands[group])
}

func (keeper *Keeper) finish(shell *keptShell) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if shell.dirTimer != nil {
		shell.dirTimer.Stop()
	}
	keeper.log("terminal: shell ended: " + shell.session.Result().String())
	keeper.shells = slices.DeleteFunc(keeper.shells, func(other *keptShell) bool { return other == shell })
	if shell.placeSerial > 0 {
		if err := os.Remove(shell.placeFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			keeper.log("terminal: cannot remove a moved shell's place: " + err.Error())
		}
	}
	if shell.attached != nil {
		shell.attached.result = shell.session.Result()
		shell.detach(ShellExited)
	}
	keeper.armIdleTimer()
	close(shell.finished)
}

func (keeper *Keeper) log(message string) {
	if keeper.options.Log != nil {
		keeper.options.Log(message)
	}
}

// detach ends the current attachment; the caller holds the keeper's mu.
func (shell *keptShell) detach(reason DetachReason) {
	shell.attached.reason = reason
	close(shell.attached.ended)
	shell.attached = nil
	// A command that prints nothing until it ends is known by what ran as it left sight.
	if busy, err := shell.session.busy(); err == nil {
		shell.busy = busy
	}
}

func (keeper *Keeper) anyAttached() bool {
	return slices.ContainsFunc(keeper.shells, func(shell *keptShell) bool { return shell.attached != nil })
}

// armIdleTimer starts the idle limit if nothing is attached to any shell and it is not
// running already, and stops it if no shell is left or there is no limit; the caller
// holds mu.
func (keeper *Keeper) armIdleTimer() {
	if len(keeper.shells) == 0 || keeper.closed || keeper.options.IdleLimit == 0 {
		keeper.stopIdleTimer()
		return
	}
	if keeper.idleTimer != nil || keeper.anyAttached() {
		return
	}
	serial := keeper.idleSerial
	keeper.idleTimer = time.AfterFunc(keeper.options.IdleLimit, func() {
		keeper.mu.Lock()
		expired := serial == keeper.idleSerial && !keeper.anyAttached()
		if expired {
			keeper.idleTimer = nil
		}
		keeper.mu.Unlock()
		if expired {
			keeper.EndAll()
		}
	})
}

// stopIdleTimer cancels the timer, including one already firing; the caller holds mu.
func (keeper *Keeper) stopIdleTimer() {
	keeper.idleSerial++
	if keeper.idleTimer != nil {
		keeper.idleTimer.Stop()
		keeper.idleTimer = nil
	}
}

// Reorder arranges the group of the first running shell it is given in the order given.
// Shells of that group it does not name follow, as they were, and it ignores shells that
// have ended or are of another group, since a page's list can be a moment behind.
func (keeper *Keeper) Reorder(ids []string) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	var group *string
	rank := make(map[*keptShell]int, len(ids))
	for _, id := range ids {
		shell := keeper.find(id)
		if shell == nil {
			continue
		}
		if group == nil {
			group = &shell.info.Group
		}
		if _, seen := rank[shell]; !seen && shell.info.Group == *group {
			rank[shell] = len(rank)
		}
	}
	slices.SortStableFunc(keeper.shells, func(a, b *keptShell) int {
		if a.info.Group != b.info.Group {
			return cmp.Compare(a.info.Group, b.info.Group)
		}
		aRank, aNamed := rank[a]
		bRank, bNamed := rank[b]
		switch {
		case aNamed && bNamed:
			return cmp.Compare(aRank, bRank)
		case aNamed:
			return -1
		case bNamed:
			return 1
		default:
			return 0
		}
	})
}

// Dir is a shell's working directory now. It attaches nothing, so it neither takes the
// shell from an attachment nor counts as showing its output. It returns ErrNoShell for
// a shell that is not running, and another error when the directory cannot be found.
func (keeper *Keeper) Dir(id string) (string, error) {
	keeper.mu.Lock()
	shell := keeper.find(id)
	keeper.mu.Unlock()
	if shell == nil {
		return "", ErrNoShell
	}
	// Outside the lock: finding it may run a program.
	return shell.session.Dir()
}

// Foreground is the command line of the program a shell runs in the foreground, or ""
// while the shell is at its prompt. As Dir, it attaches nothing, and returns ErrNoShell
// for a shell that is not running.
func (keeper *Keeper) Foreground(id string) (string, error) {
	keeper.mu.Lock()
	shell := keeper.find(id)
	keeper.mu.Unlock()
	if shell == nil {
		return "", ErrNoShell
	}
	return shell.session.Foreground()
}

// Processes are the processes below a shell, as Session.Descendants lists them. As Dir,
// it attaches nothing, and returns ErrNoShell for a shell that is not running.
func (keeper *Keeper) Processes(id string) ([]Process, error) {
	keeper.mu.Lock()
	shell := keeper.find(id)
	keeper.mu.Unlock()
	if shell == nil {
		return nil, ErrNoShell
	}
	return shell.session.Descendants()
}

// Rename sets a shell's name, which means nothing to the Keeper.
func (keeper *Keeper) Rename(id, name string) (ShellInfo, error) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	shell := keeper.find(id)
	if shell == nil {
		return ShellInfo{}, ErrNoShell
	}
	shell.info.Name = name
	return shell.info, nil
}

// Move puts a running shell in another group, after that group's shells, with the lowest
// number free there and its name kept, and gives the shell the variables set (NAME=VALUE)
// and unset (NAME) of its new place, all ROTARI_ variables, which rotari's prompt hook
// takes at the shell's next prompt; what is already running keeps its own. Moving to the
// shell's own group changes nothing. Directories the shell goes to from then on are its new
// group's; those it went to stay its old group's. It returns ErrNoShell, ErrCannotMove for
// a shell that does not follow moves, ErrTooManyInGroup at the new group's limit, and an
// error for a variable that is not a ROTARI_ one or a value holding a line break or NUL.
func (keeper *Keeper) Move(id, group string, set, unset []string) (ShellInfo, error) {
	for _, entry := range set {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !placeName(name) {
			return ShellInfo{}, fmt.Errorf("a moved shell's variable must be ROTARI_NAME=VALUE, not %q", entry)
		}
		if strings.ContainsAny(value, "\n\r\x00") {
			return ShellInfo{}, fmt.Errorf("the value of %s holds a line break or NUL, which a shell's prompt hook cannot read", name)
		}
	}
	for _, name := range unset {
		if !placeName(name) {
			return ShellInfo{}, fmt.Errorf("a moved shell's variable must be a ROTARI_ name, not %q", name)
		}
	}
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.closed {
		return ShellInfo{}, ErrKeeperClosed
	}
	shell := keeper.find(id)
	if shell == nil {
		return ShellInfo{}, ErrNoShell
	}
	if shell.info.Group == group {
		return shell.info, nil
	}
	if shell.placeFile == "" {
		return ShellInfo{}, ErrCannotMove
	}
	used := make(map[int]bool)
	for _, other := range keeper.shells {
		if other.info.Group == group {
			used[other.info.Number] = true
		}
	}
	if len(used) >= keeper.options.GroupLimit {
		return ShellInfo{}, ErrTooManyInGroup
	}
	var content strings.Builder
	fmt.Fprintf(&content, "rotari-place %d\n", shell.placeSerial+1)
	for _, entry := range set {
		content.WriteString("set " + entry + "\n")
	}
	for _, name := range unset {
		content.WriteString("unset " + name + "\n")
	}
	if err := replaceFile(shell.placeFile, []byte(content.String())); err != nil {
		return ShellInfo{}, fmt.Errorf("write the moved shell's place: %w", err)
	}
	shell.placeSerial++
	number := 1
	for used[number] {
		number++
	}
	shell.info.Group, shell.info.Number = group, number
	// At the end of its new group.
	keeper.shells = slices.DeleteFunc(keeper.shells, func(other *keptShell) bool { return other == shell })
	keeper.shells = append(keeper.shells, shell)
	slices.SortStableFunc(keeper.shells, func(a, b *keptShell) int { return cmp.Compare(a.info.Group, b.info.Group) })
	keeper.log("terminal: shell moved")
	return shell.info, nil
}

// placeName says name is one a moved shell's place may set: ROTARI_ and capitals, digits,
// or underscores, as the prompt hook accepts.
func placeName(name string) bool {
	rest, ok := strings.CutPrefix(name, "ROTARI_")
	return ok && rest != "" && !strings.ContainsFunc(rest, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
}

// KeepAlive says someone is still there, attached or not, and restarts the idle limit.
func (keeper *Keeper) KeepAlive() {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.idleTimer != nil {
		keeper.stopIdleTimer()
		keeper.armIdleTimer()
	}
}

// End ends a shell and returns once it has.
func (keeper *Keeper) End(id string) error {
	keeper.mu.Lock()
	shell := keeper.find(id)
	keeper.mu.Unlock()
	if shell == nil {
		return ErrNoShell
	}
	shell.session.Close()
	<-shell.finished
	return nil
}

// EndAll ends every shell and returns once they have, and forgets every group's
// history. Each may take a moment to hang up, so they end together rather than in turn.
func (keeper *Keeper) EndAll() {
	keeper.mu.Lock()
	shells := slices.Clone(keeper.shells)
	keeper.mu.Unlock()
	var ending sync.WaitGroup
	for _, shell := range shells {
		ending.Go(func() {
			shell.session.Close()
			<-shell.finished
		})
	}
	ending.Wait()
	keeper.mu.Lock()
	keeper.history = nil
	keeper.commands = nil
	keeper.mu.Unlock()
}

// Close ends the shells and refuses further ones.
func (keeper *Keeper) Close() {
	keeper.mu.Lock()
	keeper.closed = true
	for _, shell := range keeper.shells {
		if shell.attached != nil {
			shell.detach(KeeperClosed)
		}
	}
	keeper.stopIdleTimer()
	keeper.mu.Unlock()
	keeper.EndAll()
	// Every shell has read its files by now, and no other will start. Files in the user's
	// cache are kept, for whatever outlives the server.
	if dir := keeper.temporaryIntegration; dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			keeper.log("cannot remove the shell integration's files: " + err.Error())
		}
	}
	if dir := keeper.placeDir; dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			keeper.log("cannot remove moved shells' places: " + err.Error())
		}
	}
}

// Attachment is one caller's view of the shell.
type Attachment struct {
	keeper  *Keeper
	shell   *keptShell
	pending []byte
	// replayed is how much of what Next first returns earlier attachments took.
	replayed int
	wake     chan struct{}
	room     chan struct{}
	ended    chan struct{}
	reason   DetachReason
	result   Result
}

// Replayed is how many bytes at the start of what Next first returns an earlier
// attachment took. A terminal that shows them again must not answer the questions in
// them again: the program that asked has its answer, and may be gone.
func (attachment *Attachment) Replayed() int {
	return attachment.replayed
}

// Next returns the output so far, waiting until there is some. It returns false once
// the attachment has ended and its last output has been taken; Reason and Result are
// valid after that.
func (attachment *Attachment) Next() ([]byte, bool) {
	keeper := attachment.keeper
	for {
		keeper.mu.Lock()
		output := attachment.pending
		attachment.pending = nil
		// One taken over or detached cannot answer what it takes.
		if attachment.shell.attached == attachment {
			attachment.shell.ring.untaken = 0
		}
		keeper.mu.Unlock()
		if len(output) > 0 {
			signal(attachment.room)
			return output, true
		}
		select {
		case <-attachment.wake:
		case <-attachment.ended:
			keeper.mu.Lock()
			output := attachment.pending
			attachment.pending = nil
			keeper.mu.Unlock()
			return output, len(output) > 0
		}
	}
}

// Reason says why the attachment ended; it is valid once Next has returned false.
func (attachment *Attachment) Reason() DetachReason {
	return attachment.reason
}

// Result is how the shell ended, when Reason is ShellExited.
func (attachment *Attachment) Result() Result {
	return attachment.result
}

// current reports whether this is still the attachment in use.
func (attachment *Attachment) current() bool {
	attachment.keeper.mu.Lock()
	defer attachment.keeper.mu.Unlock()
	return attachment.shell.attached == attachment
}

// Write sends input to the shell. A tab that lost the shell cannot type into it.
func (attachment *Attachment) Write(input []byte) (int, error) {
	if !attachment.current() {
		return 0, ErrDetached
	}
	enter := bytes.ContainsAny(input, "\r\n")
	if enter {
		// A line typed before the last command's prompt settled would hide where that
		// command left the shell, so it is read now, before the line runs.
		attachment.keeper.readDir(attachment.shell)
	}
	attachment.keeper.mu.Lock()
	attachment.shell.info.ActiveAt = time.Now()
	// Enter may run a cd, seen at the prompt that follows.
	if enter {
		attachment.shell.dirPending = true
		attachment.shell.dirRead = false
		attachment.shell.dirSerial++
	} else if attachment.shell.dirRead && !attachment.shell.dirDue {
		// The next line is being typed: its echo is no prompt, and needs no reads.
		attachment.shell.dirPending = false
	}
	attachment.keeper.mu.Unlock()
	return attachment.shell.session.Write(input)
}

// Resize changes the terminal's size.
func (attachment *Attachment) Resize(rows, cols uint16) error {
	if !attachment.current() {
		return ErrDetached
	}
	return attachment.shell.session.Resize(rows, cols)
}

// ClearOutput forgets the output kept to replay, so what has been cleared from the
// screen does not come back with the next Attach. What already waits for this reader
// still arrives.
func (attachment *Attachment) ClearOutput() error {
	keeper := attachment.keeper
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if attachment.shell.attached != attachment {
		return ErrDetached
	}
	attachment.shell.ring = outputRing{limit: keeper.options.RingSize}
	return nil
}

// Detach ends the attachment and leaves the shell running; the idle limit starts if
// this was the last attachment to any shell.
// It does nothing to an attachment that has already ended.
func (attachment *Attachment) Detach() {
	keeper := attachment.keeper
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if attachment.shell.attached != attachment {
		return
	}
	attachment.shell.detach(DetachedByCaller)
	keeper.armIdleTimer()
}

// outputRing keeps the most recent output. It holds up to twice its limit, so that
// most writes do not move data.
type outputRing struct {
	limit     int
	data      []byte
	truncated bool
	// untaken is how many of the last bytes written no attachment has taken, which can be
	// more than are kept.
	untaken int
}

func (ring *outputRing) write(output []byte) {
	ring.data = append(ring.data, output...)
	ring.untaken += len(output)
	if len(ring.data) > 2*ring.limit {
		ring.data = append(ring.data[:0], ring.data[len(ring.data)-ring.limit:]...)
		ring.truncated = true
	}
}

// contents returns a copy of the recent output. Output cut at the limit starts
// after a line break when one is near, and otherwise at a whole character, so that
// a replay does not begin in the middle of one.
func (ring *outputRing) contents() []byte {
	view := ring.data
	cut := ring.truncated
	if len(view) > ring.limit {
		view = view[len(view)-ring.limit:]
		cut = true
	}
	if cut {
		if line := bytes.IndexByte(view, '\n'); line >= 0 && line < len(view)/2 {
			view = view[line+1:]
		} else {
			for skipped := 0; skipped < utf8.UTFMax-1 && len(view) > 0 && !utf8.RuneStart(view[0]); skipped++ {
				view = view[1:]
			}
		}
	}
	return bytes.Clone(view)
}
