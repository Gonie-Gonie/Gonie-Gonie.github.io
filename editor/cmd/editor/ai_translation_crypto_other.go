//go:build !windows

package main

import "errors"

var errAITranslationPlatform = errors.New("AI 번역 키를 저장하려면 Windows가 필요합니다")

func aiTranslationLocalFolder() (string, error) {
	return "", errAITranslationPlatform
}

func openAITranslationFolder(string) error {
	return errAITranslationPlatform
}

func protectAITranslationData([]byte) ([]byte, error) {
	return nil, errAITranslationPlatform
}

func unprotectAITranslationData([]byte) ([]byte, error) {
	return nil, errAITranslationPlatform
}
