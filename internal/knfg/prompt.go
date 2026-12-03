package knfg

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

var errInvalidAnswer = errors.New("no valid answer")

func newPrompter(in *bufio.Reader, out io.Writer) (func(string, bool) (bool, error), func([]string) (int, error)) {
	ask := func(question string, def bool) (bool, error) {
		suffix := " [Y/n] "
		if !def {
			suffix = " [y/N] "
		}
		for attempt := 0; attempt < 2; attempt++ {
			io.WriteString(out, question+suffix)
			line, err := in.ReadString('\n')
			if err != nil && line == "" {
				return false, err
			}
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "":
				return def, nil
			case "y", "yes":
				return true, nil
			case "n", "no":
				return false, nil
			}
			io.WriteString(out, "please answer y or n\n")
		}
		return false, errInvalidAnswer
	}

	pick := func(options []string) (int, error) {
		for i, o := range options {
			io.WriteString(out, "  "+strconv.Itoa(i+1)+") "+o+"\n")
		}
		io.WriteString(out, "which context? [1-"+strconv.Itoa(len(options))+"] ")
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return 0, err
		}
		n, convErr := strconv.Atoi(strings.TrimSpace(line))
		if convErr != nil || n < 1 || n > len(options) {
			return 0, errInvalidAnswer
		}
		return n - 1, nil
	}
	return ask, pick
}
