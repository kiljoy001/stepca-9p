package stepca9p

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/knusbaum/go9p/fs"
	"github.com/knusbaum/go9p/proto"
)

type commandOpenState struct {
	mode   proto.Mode
	buffer []byte
}

type CommandFile struct {
	*fs.BaseFile
	state *sessionState
	mu    sync.Mutex
	opens map[uint64]*commandOpenState
}

func NewCommandFile(stat *proto.Stat, state *sessionState) *CommandFile {
	return &CommandFile{
		BaseFile: fs.NewBaseFile(stat),
		state:    state,
		opens:    make(map[uint64]*commandOpenState),
	}
}

func (c *CommandFile) Open(fid uint64, omode proto.Mode) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	buffer := c.state.ctlSnapshot()
	if omode&proto.Otrunc != 0 { buffer = []byte{} }
	c.opens[fid] = &commandOpenState{mode: omode, buffer: buffer}
	return nil
}

func (c *CommandFile) Read(fid uint64, offset uint64, count uint64) ([]byte, error) {
	c.mu.Lock()
	openState, ok := c.opens[fid]
	c.mu.Unlock()
	if ok { return readWindow(openState.buffer, offset, count), nil }
	return c.state.readCtl(offset, count), nil
}

func (c *CommandFile) Write(fid uint64, offset uint64, data []byte) (uint32, error) {
	c.mu.Lock()
	if openState, ok := c.opens[fid]; ok {
		openState.buffer = writeWindow(openState.buffer, offset, data)
		buffer := append([]byte(nil), openState.buffer...)
		c.mu.Unlock()
		c.commit(buffer)
		return uint32(len(data)), nil
	}
	c.mu.Unlock()
	buffer := writeWindow(c.state.ctlSnapshot(), offset, data)
	c.commit(buffer)
	return uint32(len(data)), nil
}

func (c *CommandFile) Close(fid uint64) error {
	c.mu.Lock()
	delete(c.opens, fid)
	c.mu.Unlock()
	return nil
}

func (c *CommandFile) commit(buffer []byte) {
	c.state.setCtl(buffer)
	command := strings.TrimSpace(string(buffer))
	if command == "" { return }

	if result, ok := c.localCommandResult(command); ok {
		c.state.setData(result.Result)
		if result.Error != nil {
			c.state.setStatus(fmt.Sprintf("Error: %v", result.Error))
		} else {
			c.state.setStatus("OK!")
		}
		c.state.publishResult(result)
		return
	}

	if c.state.executor == nil {
		c.state.publishResult(CommandResult{Command: command})
		return
	}

	c.state.setStatus("Running")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	resultStr, err := c.state.executor.Execute(ctx, command)
	result := CommandResult{Command: command, Result: resultStr, Error: err}

	if err != nil {
		c.state.setData(resultStr)
		c.state.setStatus(fmt.Sprintf("Error: %v", err))
	} else {
		c.state.setData(resultStr)
		c.state.setStatus("OK!")
	}
	c.state.publishResult(result)
}

func (c *CommandFile) localCommandResult(command string) (CommandResult, bool) {
	switch strings.TrimSpace(command) {
	case "port", "server_port":
		if c.state.server == nil { return CommandResult{Command: command, Error: fmt.Errorf("port unavailable")}, true }
		port := c.state.server.Port()
		if port == 0 { return CommandResult{Command: command, Error: fmt.Errorf("port unavailable")}, true }
		return CommandResult{Command: command, Result: fmt.Sprintf("%d", port)}, true
	default:
		return CommandResult{}, false
	}
}

func (c *CommandFile) ReadAt(buf []byte, offset int64) (int, error) {
	data, err := c.Read(0, uint64(offset), uint64(len(buf)))
	if err != nil { return 0, err }
	return copy(buf, data), nil
}
func (c *CommandFile) WriteAt(buf []byte, offset int64) (int, error) {
	n, err := c.Write(0, uint64(offset), buf)
	return int(n), err
}
func (c *CommandFile) GetResult(ctx context.Context, timeout interface{}) (*CommandResult, error) {
	if ctx == nil { ctx = context.Background() }
	if d, ok := timeout.(time.Duration); ok && d > 0 { var cancel context.CancelFunc; ctx, cancel = context.WithTimeout(ctx, d); defer cancel() }
	select {
	case <-ctx.Done(): return nil, ctx.Err()
	case result := <-c.state.results: return &result, nil
	}
}

type DataFile struct {
	*fs.BaseFile
	state *sessionState
}
func NewDataFile(stat *proto.Stat, state *sessionState) *DataFile {
	return &DataFile{BaseFile: fs.NewBaseFile(stat), state: state}
}
func (d *DataFile) Read(fid uint64, offset uint64, count uint64) ([]byte, error) { return d.state.readData(offset, count), nil }
func (d *DataFile) Write(fid uint64, offset uint64, data []byte) (uint32, error) { return 0, fmt.Errorf("data is read-only") }
func (d *DataFile) Close(fid uint64) error { return nil }
func (d *DataFile) SetData(data string) { d.state.setData(data) }
func (d *DataFile) GetData() string { return d.state.getData() }

type StatusFile struct {
	*fs.BaseFile
	state *sessionState
}
func NewStatusFile(stat *proto.Stat, state *sessionState) *StatusFile {
	return &StatusFile{BaseFile: fs.NewBaseFile(stat), state: state}
}
func (s *StatusFile) Read(fid uint64, offset uint64, count uint64) ([]byte, error) { return s.state.readStatus(offset, count), nil }
func (s *StatusFile) Write(fid uint64, offset uint64, data []byte) (uint32, error) { return 0, fmt.Errorf("status is read-only") }
func (s *StatusFile) Close(fid uint64) error { return nil }
func (s *StatusFile) SetStatus(status string) { s.state.setStatus(status) }
func (s *StatusFile) GetStatus() string { return s.state.getStatus() }
