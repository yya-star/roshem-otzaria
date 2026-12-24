//go:build !windows

package main

import "errors"

func pickDatabase() (string, error) {
	return "", errors.New("בחירת קובץ זמינה ב־Windows. ניתן להדביק נתיב.")
}
