// SPDX-FileCopyrightText: 2019 The Go Language Server Authors
// SPDX-License-Identifier: BSD-3-Clause

package lsp

// This file holds the subset of the LSP types that the server uses. The order
// of the fields is the order on the wire.

type initializeResult struct {
	Capabilities serverCapabilities `json:"capabilities"`
	ServerInfo   serverInfo         `json:"serverInfo"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type serverCapabilities struct {
	TextDocumentSync   textDocumentSync     `json:"textDocumentSync"`
	CompletionProvider completionOptions    `json:"completionProvider"`
	Hover              bool                 `json:"hoverProvider"`
	DocumentSymbol     bool                 `json:"documentSymbolProvider"`
	DocumentFormatting bool                 `json:"documentFormattingProvider"`
	Definition         bool                 `json:"definitionProvider"`
	References         bool                 `json:"referencesProvider"`
	Rename             renameOptions        `json:"renameProvider"`
	SignatureHelp      signatureHelpOptions `json:"signatureHelpProvider"`
}

type renameOptions struct {
	PrepareProvider bool `json:"prepareProvider"`
}

type signatureHelpOptions struct {
	TriggerCharacters []string `json:"triggerCharacters"`
}

type textDocumentSync struct {
	OpenClose bool        `json:"openClose"`
	Change    int         `json:"change"`
	Save      saveOptions `json:"save"`
}

type saveOptions struct {
	IncludeText bool `json:"includeText"`
}

type completionOptions struct {
	TriggerCharacters []string `json:"triggerCharacters"`
}

// params is the union of the parameters of the textDocument/ methods that the
// server implements.
type params struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Version int32  `json:"version"`
		Text    string `json:"text"` // didOpen
	} `json:"textDocument"`
	Position       position        `json:"position"`       // hover, completion, navigation
	ContentChanges []contentChange `json:"contentChanges"` // didChange
	Text           *string         `json:"text"`           // didSave
	Options        struct {
		TabSize uint32 `json:"tabSize"`
	} `json:"options"` // formatting
	Context struct {
		IncludeDeclaration bool `json:"includeDeclaration"`
	} `json:"context"`
	NewName string `json:"newName"`
}

// contentChange replaces Range, or the whole document without one.
type contentChange struct {
	Range *textRange `json:"range"`
	Text  string     `json:"text"`
}

// position counts Character in UTF-16 code units.
type position struct {
	Line      uint32 `json:"line"`
	Character uint32 `json:"character"`
}

type textRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type location struct {
	URI   string    `json:"uri"`
	Range textRange `json:"range"`
}

type textEdit struct {
	Range   textRange `json:"range"`
	NewText string    `json:"newText"`
}

type workspaceEdit struct {
	Changes map[string][]textEdit `json:"changes"`
}

type signatureHelp struct {
	Signatures      []signatureInformation `json:"signatures"`
	ActiveSignature int                    `json:"activeSignature"`
	ActiveParameter int                    `json:"activeParameter"`
}

type signatureInformation struct {
	Label         string                 `json:"label"`
	Documentation *markupContent         `json:"documentation,omitempty"`
	Parameters    []parameterInformation `json:"parameters"`

	variadic bool
}

type parameterInformation struct {
	Label [2]int `json:"label"`
}

type markupContent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func markdown(s string) *markupContent { return &markupContent{"markdown", s} }

type hover struct {
	Contents *markupContent `json:"contents"`
	Range    textRange      `json:"range"`
}

type completionList struct {
	IsIncomplete bool             `json:"isIncomplete"`
	Items        []completionItem `json:"items"`
}

type completionItem struct {
	Detail        string         `json:"detail,omitempty"`
	Documentation *markupContent `json:"documentation,omitempty"`
	Kind          int            `json:"kind"`
	Label         string         `json:"label"`
}

// Completion item kinds.
const (
	itemFunction = 3
	itemField    = 5
	itemModule   = 9
	itemKeyword  = 14
	itemConstant = 21
)

type symbolInformation struct {
	Name     string   `json:"name"`
	Kind     int      `json:"kind"`
	Location location `json:"location"`
}

// Symbol kinds.
const (
	symbolClass     = 5
	symbolMethod    = 6
	symbolInterface = 11
	symbolFunction  = 12
	symbolVariable  = 13
	symbolStruct    = 23
)

type publishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Version     int32        `json:"version,omitempty"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

type diagnostic struct {
	Range    textRange `json:"range"`
	Severity int       `json:"severity"`
	Code     string    `json:"code"`
	Source   string    `json:"source"`
	Message  string    `json:"message"`
}

// Diagnostic severities.
const (
	severityError       = 1
	severityWarning     = 2
	severityInformation = 3
)
