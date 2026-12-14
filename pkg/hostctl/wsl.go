package hostctl

import (
	"strings"

	"github.com/chasoft/xlocal/pkg/wsl"
)

type WSLController struct {
	FileController
	wslIP string
}

func NewWSLController(name string) *WSLController {
	x := WSLController{}
	x.wslIP = wsl.IP()

	contents, err := wsl.ReadWindowsHosts()
	if err != nil {
		panic(err)
	}
	x.FileController = FileController{
		Path:  `C:\Windows\System32\drivers\etc\hosts`,
		Sudo:  false,
		Name:  name,
		lines: Parse(strings.NewReader(contents)),
	}
	return &x
}

func (w *WSLController) Set(ip string, alias string) error {
	return w.FileController.Set(ip, alias)
}

func (w *WSLController) SetLocal(alias string) error {
	return w.FileController.Set(w.wslIP, alias)
}

func (w *WSLController) Remove(alias string) error {
	return w.FileController.Remove(alias)
}

func (w *WSLController) Clear() error {
	return w.FileController.Clear()
}

func (w *WSLController) Apply() (bool, error) {
	changes, err := w.FileController.applyInMemory()
	if err != nil {
		return false, err
	}
	if changes {
		return true, wsl.WriteWindowsHosts(asFile(w.FileController.lines))
	}
	return false, nil
}

func (w *WSLController) List() (map[string][]*Line, error) {
	return w.FileController.List()
}
