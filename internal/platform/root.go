package platform

import (
	"os"
	"path/filepath"
)

// AppRoot возвращает корень приложения.
//
// В deployed-версии (exe лежит рядом с tools/sing-box-lx/sing-box.exe или
// configs/) корнем считается каталог исполняемого файла: приложение работает
// независимо от CWD (ярлык, проводник, autostart).
//
// В разработке (go run — exe во временном каталоге без маркеров) корнем
// остаётся текущий каталог, как раньше.
func AppRoot() (string, error) {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Dir(exe)
		// Маркеры deployed-приложения.
		if _, statErr := os.Stat(filepath.Join(candidate, "tools", "sing-box-lx", "sing-box.exe")); statErr == nil {
			return candidate, nil
		}
		if _, statErr := os.Stat(filepath.Join(candidate, "configs")); statErr == nil {
			return candidate, nil
		}
	}
	return os.Getwd()
}
