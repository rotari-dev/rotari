package hostprobe

import (
	"bytes"
	"os"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// probeNodeLoad reads how busy the node is, as the job wrapper records it at
// an attempt's start and end (executor.nodeLoadShell); nil where /proc gives
// nothing, as on macOS.
func probeNodeLoad(env Env) *model.NodeLoad {
	if env.GOOS != "linux" {
		return nil
	}
	read := func(path string) []byte {
		data, _ := os.ReadFile(env.path(path))
		return data
	}
	var node model.NodeLoad
	if fields := strings.Fields(string(read("/proc/loadavg"))); len(fields) >= 3 {
		var load model.LoadAverage
		valid := true
		for index, target := range []*float64{&load.One, &load.Five, &load.Fifteen} {
			value, err := strconv.ParseFloat(fields[index], 64)
			valid = valid && err == nil && value >= 0 && value < 1e9
			*target = value
		}
		if valid {
			node.Load = &load
		}
	}
	for _, line := range bytes.Split(read("/proc/stat"), []byte("\n")) {
		if len(line) > 3 && bytes.HasPrefix(line, []byte("cpu")) && line[3] >= '0' && line[3] <= '9' {
			node.CPUs++
		}
	}
	memory := read("/proc/meminfo")
	total, totalErr := parseMeminfo(memory, "MemTotal")
	available, availableErr := parseMeminfo(memory, "MemAvailable")
	if totalErr == nil && availableErr == nil {
		node.MemoryTotalBytes, node.MemoryAvailableBytes = &total, &available
	}
	if node == (model.NodeLoad{}) {
		return nil
	}
	return &node
}
