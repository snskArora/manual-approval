package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// checkChunks verifies what every caller relies on: each chunk can be posted
// as a comment (not blank, within the size limit, valid UTF-8).
func checkChunks(t *testing.T, chunks []string) {
	t.Helper()
	for i, chunk := range chunks {
		if strings.TrimSpace(chunk) == "" {
			t.Errorf("chunk %d is blank (%q); GitHub rejects an empty comment body", i, chunk)
		}
		if len(chunk) > maxCommentLength {
			t.Errorf("chunk %d is %d bytes, more than the limit of %d", i, len(chunk), maxCommentLength)
		}
		if !utf8.ValidString(chunk) {
			t.Errorf("chunk %d is not valid UTF-8", i)
		}
	}
}

func TestSplitLongStringShortInput(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []string
	}{
		{name: "empty", input: "", expected: nil},
		{name: "only_whitespace", input: " \n\t\n", expected: nil},
		{name: "single_line", input: "Please approve.", expected: []string{"Please approve."}},
		{
			name:     "formatting_is_untouched",
			input:    "# Plan\n\n```\n  + resource  \"a\"   {\n\t\tx = 1\n  }\n```\n",
			expected: []string{"# Plan\n\n```\n  + resource  \"a\"   {\n\t\tx = 1\n  }\n```\n"},
		},
		{
			name:     "exactly_at_the_limit",
			input:    strings.Repeat("a", maxCommentLength),
			expected: []string{strings.Repeat("a", maxCommentLength)},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := splitLongString(testCase.input)
			checkChunks(t, actual)
			if len(actual) != len(testCase.expected) {
				t.Fatalf("got %d chunks, want %d", len(actual), len(testCase.expected))
			}
			for i := range actual {
				if actual[i] != testCase.expected[i] {
					t.Errorf("chunk %d = %q, want %q", i, actual[i], testCase.expected[i])
				}
			}
		})
	}
}

// Many short lines are split between lines, and nothing is lost or reordered.
func TestSplitLongStringBreaksBetweenLines(t *testing.T) {
	line := strings.Repeat("x", 99) + "\n"
	input := strings.Repeat(line, 2000) // 200,000 bytes

	chunks := splitLongString(input)
	checkChunks(t, chunks)
	if len(chunks) != 4 {
		t.Fatalf("got %d chunks, want 4", len(chunks))
	}
	if strings.Join(chunks, "") != input {
		t.Fatal("joining the chunks does not give back the input")
	}
	for i, chunk := range chunks {
		if !strings.HasSuffix(chunk, "\n") {
			t.Errorf("chunk %d does not end at a line break", i)
		}
	}
}

// A single token longer than the limit used to produce an empty chunk followed
// by one oversized chunk, and both were rejected by the API.
func TestSplitLongStringUnbrokenToken(t *testing.T) {
	input := strings.Repeat("a", 70000)

	chunks := splitLongString(input)
	checkChunks(t, chunks)
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if strings.Join(chunks, "") != input {
		t.Fatal("joining the chunks does not give back the input")
	}
}

// A hard cut must not land in the middle of a multi-byte character.
func TestSplitLongStringUnbrokenMultiByteToken(t *testing.T) {
	input := "a" + strings.Repeat("✅", 30000) // 1 + 90,000 bytes, no whitespace

	chunks := splitLongString(input)
	checkChunks(t, chunks)
	if strings.Join(chunks, "") != input {
		t.Fatal("joining the chunks does not give back the input")
	}
}

// Splitting a long line used to go through strings.Fields, which collapsed
// every run of whitespace into a single space.
func TestSplitLongStringKeepsWhitespaceInLongLine(t *testing.T) {
	prefix := "a   b\t\tc    "
	input := prefix + strings.Repeat("word ", 20000) // one line, about 100,000 bytes

	chunks := splitLongString(input)
	checkChunks(t, chunks)
	if !strings.HasPrefix(chunks[0], prefix) {
		t.Fatalf("whitespace was changed: chunk starts with %q, want %q", chunks[0][:len(prefix)], prefix)
	}
	// Only the single separator at each cut is dropped.
	if strings.Join(chunks, " ") != input {
		t.Fatal("joining the chunks with a space does not give back the input")
	}
}

// A long line in the middle keeps the lines before and after it intact.
func TestSplitLongStringLongLineBetweenShortLines(t *testing.T) {
	longLine := strings.Repeat("a", 70000)
	input := "before\n" + longLine + "\nafter\n"

	chunks := splitLongString(input)
	checkChunks(t, chunks)
	if strings.Join(chunks, "") != input {
		t.Fatal("joining the chunks does not give back the input")
	}
	if chunks[0] != "before\n" {
		t.Errorf("first chunk = %q, want %q", chunks[0], "before\n")
	}
	if !strings.HasSuffix(chunks[len(chunks)-1], "\nafter\n") {
		t.Errorf("last chunk does not end with the trailing line")
	}
}

func TestSplitLongLine(t *testing.T) {
	testCases := []struct {
		name      string
		line      string
		maxL      int
		expected  []string
		wantSplit bool
	}{
		{name: "fits", line: "abc def", maxL: 10, expected: []string{"abc def"}, wantSplit: false},
		{name: "breaks_at_whitespace", line: "abc def ghi", maxL: 8, expected: []string{"abc def", "ghi"}, wantSplit: true},
		{name: "separator_exactly_at_limit", line: "abcd efgh", maxL: 4, expected: []string{"abcd", "efgh"}, wantSplit: true},
		{name: "no_whitespace", line: "abcdefghij", maxL: 4, expected: []string{"abcd", "efgh", "ij"}, wantSplit: true},
		{name: "keeps_inner_whitespace", line: "a  b\tc defg", maxL: 8, expected: []string{"a  b\tc", "defg"}, wantSplit: true},
		{name: "multi_byte_not_cut", line: "a✅✅", maxL: 5, expected: []string{"a✅", "✅"}, wantSplit: true},
		{name: "leading_whitespace_then_long_token", line: " abcdefgh", maxL: 4, expected: []string{" abc", "defg", "h"}, wantSplit: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual, split := splitLongLine(testCase.line, testCase.maxL)
			if split != testCase.wantSplit {
				t.Errorf("split = %v, want %v", split, testCase.wantSplit)
			}
			if len(actual) != len(testCase.expected) {
				t.Fatalf("got %q, want %q", actual, testCase.expected)
			}
			for i := range actual {
				if actual[i] != testCase.expected[i] {
					t.Errorf("piece %d = %q, want %q (all: %q)", i, actual[i], testCase.expected[i], actual)
				}
				if len(actual[i]) > testCase.maxL {
					t.Errorf("piece %d is %d bytes, more than %d", i, len(actual[i]), testCase.maxL)
				}
			}
		})
	}
}
