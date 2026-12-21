package main

import (
	"strings"

	"github.com/rotari-dev/rotari/internal/jobfilter"
)

// retryConditionFlag holds --retry-on or --no-retry-on values, checked as
// they are given and kept in canonical form.
type retryConditionFlag []string

func (flag *retryConditionFlag) String() string {
	if flag == nil {
		return ""
	}
	return strings.Join(*flag, ",")
}

func (flag *retryConditionFlag) Reset() {
	*flag = nil
}

func (flag *retryConditionFlag) Set(value string) error {
	condition, err := jobfilter.ParseRetryCondition(value)
	if err != nil {
		return err
	}
	*flag = append(*flag, condition)
	return nil
}
