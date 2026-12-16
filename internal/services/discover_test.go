package services

import (
	"context"
	"errors"
	"io"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestClassifySystemdStatus(t *testing.T) {
	tests := []struct {
		name       string
		out        string
		err        error
		wantStatus string
	}{
		{
			name:       "active normal",
			out:        "active\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "active with preceding stderr noise",
			out:        "mesg: ttyname failed: Inappropriate ioctl for device\nactive\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "reloading",
			out:        "reloading\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "activating",
			out:        "activating\n",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
		{
			name:       "failed",
			out:        "failed\n",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
		{
			name:       "inactive genuine stopped",
			out:        "inactive\n",
			err:        &ssh.ExitError{},
			wantStatus: "stopped",
		},
		{
			name:       "deadline exceeded must NOT report stopped",
			out:        "",
			err:        context.DeadlineExceeded,
			wantStatus: "attention",
		},
		{
			name:       "ssh EOF must NOT report stopped",
			out:        "",
			err:        io.EOF,
			wantStatus: "attention",
		},
		{
			name:       "empty output with exit error must NOT report stopped",
			out:        "  \n ",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotStatus, gotDetail := classifySystemdStatus(tc.out, tc.err)
			if gotStatus != tc.wantStatus {
				t.Fatalf("classifySystemdStatus(%q, %v) = (%q, %q), want status %q", tc.out, tc.err, gotStatus, gotDetail, tc.wantStatus)
			}
		})
	}
}

func TestClassifyCustomStatus(t *testing.T) {
	if st, _ := classifyCustomStatus(nil); st != "running" {
		t.Fatalf("nil err: got %q want running", st)
	}
	if st, _ := classifyCustomStatus(&ssh.ExitError{}); st != "stopped" {
		t.Fatalf("ExitError: got %q want stopped", st)
	}
	if st, _ := classifyCustomStatus(context.DeadlineExceeded); st != "attention" {
		t.Fatalf("DeadlineExceeded: got %q want attention", st)
	}
	if st, _ := classifyCustomStatus(errors.New("ssh: connection reset")); st != "attention" {
		t.Fatalf("transport error: got %q want attention", st)
	}
}
