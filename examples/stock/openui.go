package main

import (
	"embed"
	"strings"

	"github.com/compdani/pocketbase-mcp/chat/provider"
)

//go:embed openui/*.openui
var demoUI embed.FS

func demoUIChunks(command string) []provider.Chunk {
	switch command {
	case "openui dashboard", "openui charts", "openui cards", "openui form":
	default:
		return nil
	}
	source, err := demoUI.ReadFile("openui/" + strings.TrimPrefix(command, "openui ") + ".openui")
	if err != nil {
		return nil
	}
	// OpenUI statements are separated by newlines. Stream one at a time.
	var chunks []provider.Chunk
	for _, line := range strings.SplitAfter(strings.TrimSpace(string(source)), "\n") {
		chunks = append(chunks, provider.Chunk{Kind: provider.ChunkText, Text: line})
	}
	return append(chunks, provider.Chunk{Kind: provider.ChunkDone})
}
