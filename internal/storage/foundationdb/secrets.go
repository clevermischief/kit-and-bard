package foundationdb

import "log/slog"

func (User) LogValue() slog.Value             { return slog.StringValue("[REDACTED]") }
func (ReadUsersRow) LogValue() slog.Value     { return slog.StringValue("[REDACTED]") }
func (ClaimAdminParams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }
func (AddMemberParams) LogValue() slog.Value  { return slog.StringValue("[REDACTED]") }
