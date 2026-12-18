package executor

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

const slurmMemoryQueryTimeout = 5 * time.Second

func slurmMemoryAccountingCommand(jobID string) []string {
	return []string{
		"sacct", "--noheader", "--parsable2", "--jobs", jobID,
		"--format=JobID,State,MaxRSS,ReqMem",
	}
}

func slurmMemoryAccounting(jobID string) (model.SlurmMemoryEvidence, bool, error) {
	command := slurmMemoryAccountingCommand(jobID)
	ctx, cancel := context.WithTimeout(context.Background(), slurmMemoryQueryTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, command[0], command[1:]...).CombinedOutput()
	if ctx.Err() != nil {
		return model.SlurmMemoryEvidence{}, false, fmt.Errorf("sacct memory query deadline exceeded")
	}
	if err != nil {
		return model.SlurmMemoryEvidence{}, false, SchedulerCommandHint("sacct", output, err)
	}
	return parseSlurmMemoryAccounting(jobID, output)
}

func parseSlurmMemoryAccounting(jobID string, output []byte) (model.SlurmMemoryEvidence, bool, error) {
	if strings.TrimSpace(jobID) == "" {
		return model.SlurmMemoryEvidence{}, false, fmt.Errorf("empty Slurm job ID")
	}
	if strings.TrimSpace(string(output)) == "" {
		return model.SlurmMemoryEvidence{}, false, nil
	}
	var evidence model.SlurmMemoryEvidence
	foundAllocation := false
	foundRow := false
	var maxRSS float64
	maxRSSFound := false
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(strings.TrimSpace(line), "|"), "|")
		if len(fields) < 4 {
			return model.SlurmMemoryEvidence{}, false, fmt.Errorf("malformed sacct memory row")
		}
		rowID := strings.TrimSpace(fields[0])
		isAllocation := rowID == jobID
		isStep := strings.HasPrefix(rowID, jobID+".") && len(rowID) > len(jobID)+1
		if !isAllocation && !isStep {
			continue
		}
		foundRow = true
		state := strings.TrimSpace(fields[1])
		maxRSSText := strings.TrimSpace(fields[2])
		reqMem := strings.TrimSpace(fields[3])
		if isAllocation {
			if foundAllocation && (evidence.State != state || evidence.ReqMem != reqMem) {
				return model.SlurmMemoryEvidence{}, false, fmt.Errorf("ambiguous sacct allocation rows")
			}
			foundAllocation = true
			evidence.State = state
			evidence.ReqMem = reqMem
		}
		if isStep && isSlurmOutOfMemoryState(state) {
			evidence.OOMStepID = rowID
			evidence.OOMStepState = state
		}
		if maxRSSText == "" || maxRSSText == "Unknown" || maxRSSText == "N/A" {
			continue
		}
		bytes, ok := parseSlurmMemoryBytes(maxRSSText)
		if !ok {
			if evidence.Error == "" {
				evidence.Error = "sacct returned an unsupported MaxRSS value"
			}
			continue
		}
		if !maxRSSFound || bytes > maxRSS {
			maxRSSFound = true
			maxRSS = bytes
			evidence.MaxRSS = maxRSSText
			evidence.MaxRSSStepID = rowID
		}
	}
	if !foundRow {
		return model.SlurmMemoryEvidence{}, false, nil
	}
	evidence.MemoryExceeded = slurmMemoryExceeded(evidence)
	return evidence, true, nil
}

func slurmMemoryExceeded(evidence model.SlurmMemoryEvidence) bool {
	reqMem := strings.TrimSpace(evidence.ReqMem)
	if !strings.HasSuffix(strings.ToLower(reqMem), "n") {
		return false
	}
	reqMem = strings.TrimSuffix(strings.TrimSuffix(reqMem, "n"), "N")
	maxRSSBytes, maxRSSValid := parseSlurmMemoryBytes(evidence.MaxRSS)
	reqMemBytes, reqMemValid := parseSlurmMemoryBytes(reqMem)
	return maxRSSValid && reqMemValid && maxRSSBytes > reqMemBytes
}

func isSlurmOutOfMemoryState(state string) bool {
	return strings.Contains(strings.ToUpper(state), "OUT_OF_MEMORY")
}

func parseSlurmMemoryBytes(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	end := 0
	for end < len(value) && (value[end] >= '0' && value[end] <= '9' || value[end] == '.') {
		end++
	}
	if end == 0 || strings.Count(value[:end], ".") > 1 {
		return 0, false
	}
	number, err := strconv.ParseFloat(value[:end], 64)
	if err != nil || number < 0 || math.IsInf(number, 0) || math.IsNaN(number) {
		return 0, false
	}
	unit := strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(value[end:]), "B"))
	multipliers := map[string]float64{
		"":  1,
		"K": 1024,
		"M": 1024 * 1024,
		"G": 1024 * 1024 * 1024,
		"T": 1024 * 1024 * 1024 * 1024,
		"P": 1024 * 1024 * 1024 * 1024 * 1024,
	}
	multiplier, ok := multipliers[unit]
	if !ok || number*multiplier > math.MaxUint64 {
		return 0, false
	}
	return number * multiplier, true
}
