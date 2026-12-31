package main

import (
	"os"
	"os/exec"
)

const suffix = ""

func configure(*exec.Cmd) {}

func requestClose(p *os.Process) {
	_ = p.Signal(os.Interrupt)
}
