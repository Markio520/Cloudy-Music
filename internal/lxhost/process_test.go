package lxhost

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"
)

type processProbe struct {
	PID         int
	Dir         string
	Inherited   bool
	CorrectArgs bool
}

// SimulateWorker is selected only by TestMain for the non-JSON "!" prefix.
// It has no command execution, file access or network capabilities.
func SimulateWorker(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	line, e := r.ReadString('\n')
	if e != nil {
		return e
	}
	if line != "!info\n" && line != "!wait\n" {
		return errors.New("unknown worker test")
	}
	dir, e := os.Getwd()
	if e != nil {
		return e
	}
	probe := processProbe{PID: os.Getpid(), Dir: dir, Inherited: os.Getenv("CLOUDY_IPC_TEST") != "" || os.Getenv("PATH") != "", CorrectArgs: len(os.Args) == 2 && os.Args[1] == "--cloudy-lx-worker"}
	if e = json.NewEncoder(out).Encode(probe); e != nil {
		return e
	}
	if line == "!wait\n" {
		time.Sleep(30 * time.Second)
	}
	return nil
}
