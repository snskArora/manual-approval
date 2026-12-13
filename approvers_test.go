package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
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

// newApproversTestClient returns a client whose only known org team is
// "org/platform-team", with the given members. Every other team lookup is
// answered with 404, as GitHub does when an approver is a plain user.
func newApproversTestClient(t *testing.T, teamMembers []string) *github.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/orgs/org/teams/platform-team/members" {
			http.NotFound(w, r)
			return
		}
		members := make([]*github.User, 0, len(teamMembers))
		for _, login := range teamMembers {
			members = append(members, &github.User{Login: github.String(login)})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(members); err != nil {
			t.Errorf("encoding response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client := github.NewClient(server.Client())
	baseURL, err := url.Parse(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	client.BaseURL = baseURL
	return client
}

func TestRetrieveApprovers(t *testing.T) {
	testCases := []struct {
		name             string
		approvers        string
		minimumApprovals string
		initiator        string
		excludeInitiator string
		teamMembers      []string
		expected         []string
		expectedError    string
	}{
		{
			name:             "plain_users",
			approvers:        "alice, bob",
			excludeInitiator: "false",
			expected:         []string{"alice", "bob"},
		},
		{
			name:             "empty_entries_are_skipped",
			approvers:        "alice,, bob, ",
			minimumApprovals: "2",
			excludeInitiator: "false",
			expected:         []string{"alice", "bob"},
		},
		{
			name:             "empty_entries_do_not_count_towards_minimum",
			approvers:        "alice,,",
			minimumApprovals: "2",
			excludeInitiator: "false",
			expectedError:    "greater than the total number of approvers",
		},
		{
			name:             "team_member_listed_twice_with_other_case",
			approvers:        "alice, platform-team",
			excludeInitiator: "false",
			teamMembers:      []string{"Alice", "bob"},
			expected:         []string{"alice", "bob"},
		},
		{
			name:             "initiator_excluded_other_approver_remains",
			approvers:        "alice, bob",
			initiator:        "Alice",
			excludeInitiator: "true",
			expected:         []string{"bob"},
		},
		{
			name:             "initiator_is_the_only_approver",
			approvers:        "alice",
			initiator:        "alice",
			excludeInitiator: "true",
			expectedError:    "no approvers left after excluding the workflow initiator 'alice'",
		},
		{
			name:             "initiator_is_the_only_team_member",
			approvers:        "platform-team",
			initiator:        "alice",
			excludeInitiator: "true",
			teamMembers:      []string{"alice"},
			expectedError:    "no approvers left after excluding the workflow initiator 'alice'",
		},
		{
			name:             "only_separators",
			approvers:        " , ,",
			excludeInitiator: "false",
			expectedError:    "no approvers found",
		},
		{
			name:             "empty_team",
			approvers:        "platform-team",
			excludeInitiator: "false",
			teamMembers:      []string{},
			expectedError:    "no approvers found",
		},
		{
			name:             "negative_minimum_approvals",
			approvers:        "alice, bob",
			minimumApprovals: "-1",
			excludeInitiator: "false",
			expectedError:    "cannot be negative",
		},
		{
			name:             "zero_minimum_approvals_means_all",
			approvers:        "alice, bob",
			minimumApprovals: "0",
			excludeInitiator: "false",
			expected:         []string{"alice", "bob"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(envVarApprovers, testCase.approvers)
			t.Setenv(envVarMinimumApprovals, testCase.minimumApprovals)
			t.Setenv(envVarWorkflowInitiator, testCase.initiator)
			t.Setenv(envVarExcludeWorkflowInitiatorAsApprover, testCase.excludeInitiator)

			actual, err := retrieveApprovers(newApproversTestClient(t, testCase.teamMembers), "org")

			if testCase.expectedError != "" {
				if err == nil {
					t.Fatalf("expected an error containing %q, got approvers %v", testCase.expectedError, actual)
				}
				if !strings.Contains(err.Error(), testCase.expectedError) {
					t.Fatalf("expected an error containing %q, got %q", testCase.expectedError, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(testCase.expected, actual) {
				t.Fatalf("expected %v actual %v", testCase.expected, actual)
			}
		})
	}
}
