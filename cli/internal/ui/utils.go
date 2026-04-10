package ui

import (
	"fmt"
	"os/exec"
	"runtime"
)

func OpenBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		// #nosec G204
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		// #nosec G204
		err = exec.Command("open", url).Start()
	case "linux":
		// #nosec G204
		err = exec.Command("xdg-open", url).Start()
	}
	if err != nil {
		fmt.Printf("Open this link in browser: %s\n", url)
	}
}
