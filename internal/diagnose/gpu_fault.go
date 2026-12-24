package diagnose

import (
	"regexp"
	"strings"
)

// gpuFaultPatterns match the lines that show a fault of an NVIDIA GPU or its
// driver, the ones that say most about it first. A line that a job on a sound
// node can print is left out, such as a script's own "cuda False" or a driver
// too old for the job's CUDA.
var gpuFaultPatterns = []*regexp.Regexp{
	regexp.MustCompile(`unable to determine the device handle for gpu`),
	regexp.MustCompile(`gpu has fallen off the bus|gpu is lost`),
	regexp.MustCompile(`nvrm: xid`),
	regexp.MustCompile(`uncorrectable ecc error|\bcuda_error_ecc_uncorrectable\b|\bcudaerroreccuncorrectable\b`),
	regexp.MustCompile(`failed to initialize nvml|nvidia-smi has failed|\bcuda_error_system_driver_mismatch\b`),
	regexp.MustCompile(`cuda driver initialization failed|cuda unknown error`),
	regexp.MustCompile(`no cuda-capable device|found no nvidia driver on your system`),
}

// maxGPUFaultLength bounds the line GPUFault returns.
const maxGPUFaultLength = 300

// GPUFault is the line of log that says most of a fault of the GPU or its
// driver, "" without one. It looks past what ended the job, which Diagnose
// ranks first: a script that finds no GPU can fail for want of a command. It
// means nothing for a job that was given no GPU.
func GPUFault(log string) string {
	lines := strings.Split(ansiEscapeSequence.ReplaceAllString(log, ""), "\n")
	for _, pattern := range gpuFaultPatterns {
		for index := len(lines) - 1; index >= 0; index-- {
			line := strings.Join(strings.Fields(lines[index]), " ")
			if !pattern.MatchString(strings.ToLower(line)) {
				continue
			}
			if runes := []rune(line); len(runes) > maxGPUFaultLength {
				line = string(runes[:maxGPUFaultLength]) + "…"
			}
			return strings.ToValidUTF8(line, "\uFFFD")
		}
	}
	return ""
}
