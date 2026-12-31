package main

import (
	"os"
	"os/exec"
)

const suffix = ""

func configure(*exec.Cmd) {}

func (w *mirrorWindow) requestClose(p *os.Process) {
	_ = p.Signal(os.Interrupt)
}
