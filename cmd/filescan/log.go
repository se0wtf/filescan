package main

import (
	"io"
	"os"

	"github.com/rs/zerolog"
	"github.com/se0wtf/filescan/internal/config"
	"golang.org/x/term"
)

func logger(c config.Config, operation string) zerolog.Logger {
	var out io.Writer = os.Stderr
	if term.IsTerminal(int(os.Stderr.Fd())) {
		out = zerolog.ConsoleWriter{Out: os.Stderr}
	}
	level, _ := zerolog.ParseLevel(c.LogLevel)
	if c.Quiet {
		level = zerolog.Disabled
	}
	return zerolog.New(out).Level(level).With().Timestamp().Str("operation", operation).Logger()
}
