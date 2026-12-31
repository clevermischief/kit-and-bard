package tenantdb

import "log/slog"

// LogValue prevents accidental logging of stored password hashes.
func (User) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// LogValue prevents encrypted credentials from being logged or serialized by slog.
func (YotoAccount) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// LogValue protects the password-bearing insertion parameters as well.
func (ClaimAdminParams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// LogValue protects the password-bearing insertion parameters as well.
func (AddMemberParams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// LogValue protects encrypted refresh insertion parameters.
func (SaveAccountParams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }
