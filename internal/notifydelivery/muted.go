package notifydelivery

import (
	"fmt"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/notificationlog"
)

// openLog returns the notification log under masterDir, or under the resolved
// master directory when masterDir is empty.
func openLog(masterDir string) (notificationlog.Log, error) {
	if masterDir == "" {
		return notificationlog.Default()
	}
	return notificationlog.Open(masterDir), nil
}

// muted reports whether a bell in masterDir turns off project's Webhook and
// command. It is read for each delivery, so switching a bell also affects
// runs already active. On an error the caller warns and delivers: a lost
// failure notice is worse than an unwanted one.
func muted(masterDir, baseDir, project string) (bool, error) {
	log, err := openLog(masterDir)
	if err == nil {
		var bells notificationlog.Muted
		if bells, err = log.Muted(); err == nil {
			if baseDir, err = filepath.Abs(baseDir); err == nil {
				return bells.Mutes(baseDir, project), nil
			}
		}
	}
	return false, fmt.Errorf("notifying whatever the notification bells say: %w", err)
}
