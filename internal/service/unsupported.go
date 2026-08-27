//go:build !linux && !windows

package service

// newManager 在非 Linux / Windows 平台返回 ErrUnsupported。
func newManager(opts Options) (Manager, error) {
	return nil, ErrUnsupported
}

// Run 在非 Linux / Windows 平台返回 ErrUnsupported。
func Run(opts Options) error {
	return ErrUnsupported
}
