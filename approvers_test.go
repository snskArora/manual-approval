package main

import (
	"reflect"
	"testing"

	"github.com/google/go-github/v43/github"
)

func TestDeduplicateUsers(t *testing.T) {
	testCases := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "with_duplicate_user",
			input:    []string{"first", "second", "first"},
			expected: []string{"first", "second"},
		},
		{
			name:     "with_case_variant_duplicate_user",
			input:    []string{"alice", "Alice", "bob", "ALICE"},
			expected: []string{"alice", "bob"},
		},
		{
			name:     "without_duplicate_user",
			input:    []string{"first", "second"},
			expected: []string{"first", "second"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := deduplicateUsers(testCase.input)
			if !reflect.DeepEqual(testCase.expected, actual) {
				t.Fatalf(
					"unequal depulicated: expected %v actual %v",
					testCase.expected,
					actual,
				)
			}
		})
	}
}

// A single person listed under two spellings (for example once by hand and
// once through a team expansion) must not be able to satisfy two approvals.
func TestCaseVariantApproverCannotApproveTwice(t *testing.T) {
	approvers := deduplicateUsers([]string{"alice", "Alice", "bob"})
	comment := func(login, body string) *github.IssueComment {
		return &github.IssueComment{User: &github.User{Login: github.String(login)}, Body: github.String(body)}
	}
	comments := []*github.IssueComment{comment("alice", "approve"), comment("Alice", "approve")}

	status, _, err := approvalFromComments(comments, approvers, 2, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if status != approvalStatusPending {
		t.Fatalf("got status %s with two comments from one person, want %s", status, approvalStatusPending)
	}

	comments = append(comments, comment("bob", "approve"))
	status, _, err = approvalFromComments(comments, approvers, 2, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if status != approvalStatusApproved {
		t.Fatalf("got status %s after a second person approved, want %s", status, approvalStatusApproved)
	}
}
