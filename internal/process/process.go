package process

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"lazy-apt/internal/domain"
)

// Process executes one package manager command on a pseudo-terminal.
type Process struct {
	cmd       *exec.Cmd
	master    *os.File
	events    chan domain.Event
	done      chan struct{}
	readDone  chan struct{}
	closeOnce sync.Once

	mu        sync.Mutex
	modifying bool
	exitCode  int
	err       error
}

// Start launches cmd attached to a PTY and streams its output as domain events.
func Start(cmd *exec.Cmd, translator domain.Translator) (domain.Process, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		return nil, err
	}
	slave.Close()

	p := &Process{
		cmd:      cmd,
		master:   master,
		events:   make(chan domain.Event, 64),
		done:     make(chan struct{}),
		readDone: make(chan struct{}),
	}
	p.resize(120, 40)
	go p.readLoop(translator)
	go p.waitLoop()
	return p, nil
}

func (p *Process) Events() <-chan domain.Event { return p.events }

func (p *Process) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.master == nil {
		return 0, errors.New("el proceso ya ha terminado")
	}
	return p.master.Write(data)
}

func (p *Process) Resize(width, height int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.resize(width, height)
}

func (p *Process) resize(width, height int) error {
	return setWinsize(p.master, width, height)
}

// Cancel interrupts the operation only before it modifies packages.
func (p *Process) Cancel() error {
	p.mu.Lock()
	modifying := p.modifying
	p.mu.Unlock()
	if modifying {
		return errors.New("la operación ya ha comenzado a modificar paquetes y no se puede cancelar")
	}
	if p.cmd.Process == nil {
		return errors.New("el proceso no está en ejecución")
	}
	if err := p.cmd.Process.Signal(os.Interrupt); err != nil {
		return err
	}
	return nil
}

func (p *Process) Close() error {
	p.closeOnce.Do(func() {
		close(p.done)
		if p.cmd.Process != nil {
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
			_ = p.cmd.Process.Kill()
		}
		_ = p.master.Close()
	})
	return nil
}

func (p *Process) waitLoop() {
	err := p.cmd.Wait()
	p.mu.Lock()
	p.err = err
	p.exitCode = exitCode(err)
	p.mu.Unlock()

	select {
	case <-p.readDone:
	case <-time.After(2 * time.Second):
	case <-p.done:
	}
	p.send(domain.Event{Kind: domain.EventFinished, ExitCode: exitCode(err), Err: err})
	close(p.events)
}

func (p *Process) readLoop(translator domain.Translator) {
	defer close(p.readDone)
	var pending []byte
	buffer := make([]byte, 4096)
	for {
		n, err := p.master.Read(buffer)
		if n > 0 {
			pending = append(pending, buffer[:n]...)
			for {
				index := bytes.IndexAny(pending, "\r\n")
				if index < 0 {
					break
				}
				line := string(pending[:index])
				pending = pending[index+1:]
				p.emitLine(line, translator)
			}
			if len(pending) > 8192 {
				p.emitLine(string(pending), translator)
				pending = nil
			}
		}
		if err != nil {
			if len(pending) > 0 {
				p.emitLine(string(pending), translator)
			}
			return
		}
	}
}

func (p *Process) emitLine(line string, translator domain.Translator) {
	clean := Sanitize(line)
	if clean == "" {
		return
	}
	p.send(domain.Event{Kind: domain.EventLine, Text: clean})
	if translator == nil {
		return
	}
	for _, event := range translator.Translate(clean) {
		if event.Modifying {
			p.mu.Lock()
			p.modifying = true
			p.mu.Unlock()
		}
		p.send(event)
	}
}

func (p *Process) send(event domain.Event) {
	select {
	case p.events <- event:
	case <-p.done:
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
