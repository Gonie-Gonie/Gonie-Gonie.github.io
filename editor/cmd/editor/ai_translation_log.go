package main

import (
	"strings"

	"github.com/wailsapp/wails/v2/pkg/logger"
)

// Wails can log the original bridge message when argument parsing or dispatch
// fails, and callback responses at trace level. A translation bridge message
// can contain a key, private text, or the saved profile context.
type aiPrivateLogger struct{ logger.Logger }

func redactAIBridgeLog(message string) string {
	for _, marker := range []string{"SaveAITranslationSettings", "RefreshAITranslationContext", "TranslateToEnglish", `"api_key"`, `"context_summary"`} {
		if strings.Contains(message, marker) {
			return "AI translation bridge message omitted"
		}
	}
	return message
}

func (l aiPrivateLogger) Print(message string)   { l.Logger.Print(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Trace(message string)   { l.Logger.Trace(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Debug(message string)   { l.Logger.Debug(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Info(message string)    { l.Logger.Info(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Warning(message string) { l.Logger.Warning(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Error(message string)   { l.Logger.Error(redactAIBridgeLog(message)) }
func (l aiPrivateLogger) Fatal(message string)   { l.Logger.Fatal(redactAIBridgeLog(message)) }
