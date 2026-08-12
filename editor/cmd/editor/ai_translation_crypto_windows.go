package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func aiTranslationLocalFolder() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
}

func openAITranslationFolder(path string) error {
	directory, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, directory, nil, nil, windows.SW_SHOWNORMAL)
}

func protectAITranslationData(data []byte) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(data)), Data: unsafe.SliceData(data)}
	var output windows.DataBlob
	err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	return copyAITranslationData(output, err)
}

func unprotectAITranslationData(data []byte) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(data)), Data: unsafe.SliceData(data)}
	var output windows.DataBlob
	err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	return copyAITranslationData(output, err)
}

func copyAITranslationData(output windows.DataBlob, err error) ([]byte, error) {
	if output.Data == nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	data := unsafe.Slice(output.Data, int(output.Size))
	defer clear(data)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), data...), nil
}
