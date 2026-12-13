package main

import (
	"os"
	"strings"
	"time"
)

const (
	defaultPollingInterval time.Duration = 10 * time.Second

	envVarRepoFullName                       string = "GITHUB_REPOSITORY"
	envVarRunID                              string = "GITHUB_RUN_ID"
	envVarRepoOwner                          string = "GITHUB_REPOSITORY_OWNER"
	envVarWorkflowInitiator                  string = "GITHUB_ACTOR"
	envVarToken                              string = "INPUT_SECRET"
	envVarApprovers                          string = "INPUT_APPROVERS"
	envVarMinimumApprovals                   string = "INPUT_MINIMUM-APPROVALS"
	envVarIssueTitle                         string = "INPUT_ISSUE-TITLE"
	envVarIssueBody                          string = "INPUT_ISSUE-BODY"
	envVarIssueLabels                        string = "INPUT_ISSUE-LABELS"
	envVarIssueBodyFilePath                  string = "INPUT_ISSUE-BODY-FILE-PATH"
	envVarExcludeWorkflowInitiatorAsApprover string = "INPUT_EXCLUDE-WORKFLOW-INITIATOR-AS-APPROVER"
	envVarAdditionalApprovedWords            string = "INPUT_ADDITIONAL-APPROVED-WORDS"
	envVarAdditionalDeniedWords              string = "INPUT_ADDITIONAL-DENIED-WORDS"
	envVarFailOnDenial                       string = "INPUT_FAIL-ON-DENIAL"
	envVarTargetRepoOwner                    string = "INPUT_TARGET-REPOSITORY-OWNER"
	envVarTargetRepo                         string = "INPUT_TARGET-REPOSITORY"
	envVarPollingIntervalSeconds             string = "INPUT_POLLING-INTERVAL-SECONDS"
	envVarCloseIssueMeansDenial              string = "INPUT_CLOSE-ISSUE-MEANS-DENIAL"
	envVarAllowCommentReasons                string = "INPUT_ALLOW-COMMENT-REASONS"
	envVarAdditionalWordsAsRegex             string = "INPUT_ADDITIONAL-WORDS-AS-REGEX"
)

var (
	additionalApprovedWords = readAdditionalWords(envVarAdditionalApprovedWords)
	additionalDeniedWords   = readAdditionalWords(envVarAdditionalDeniedWords)

	approvedWords = append([]string{"approved", "approve", "lgtm", "yes"}, additionalApprovedWords...)
	deniedWords   = append([]string{"denied", "deny", "no"}, additionalDeniedWords...)

	// additionalWordsAsRegex controls how approval and denial words are placed
	// in the match pattern: as regular expressions (true, the default and the
	// behavior before the input existed) or as literal text (false). It is set
	// from the additional-words-as-regex input in main.
	additionalWordsAsRegex = true
)

func readAdditionalWords(envVar string) []string {
	return parseAdditionalWords(os.Getenv(envVar))
}

// parseAdditionalWords splits a comma separated list of user provided words.
// Empty entries (a trailing comma, a doubled comma, or only whitespace) are
// dropped: an empty word would otherwise turn into a pattern that matches a
// comment made of nothing but punctuation, such as "!!" or ".".
func parseAdditionalWords(rawValue string) []string {
	words := []string{}
	for _, word := range strings.Split(rawValue, ",") {
		// no leading or trailing spaces in user provided words.
		if trimmed := strings.TrimSpace(word); trimmed != "" {
			words = append(words, trimmed)
		}
	}
	return words
}
