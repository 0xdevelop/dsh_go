package dg_ability_desktop_model

type DGOptions struct {
	Title        string
	StartService func() error
	StopService  func()
	ServiceReady func() bool
	ManagerURL   func() string
	LogPath      string
	IconPNG      []byte
}
