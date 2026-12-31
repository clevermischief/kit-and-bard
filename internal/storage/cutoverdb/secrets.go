package cutoverdb

import "log/slog"

func (User) LogValue() slog.Value                { return slog.StringValue("[REDACTED]") }
func (YotoAccount) LogValue() slog.Value         { return slog.StringValue("[REDACTED]") }
func (ReadUsersRow) LogValue() slog.Value        { return slog.StringValue("[REDACTED]") }
func (ReadYotoAccountsRow) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }
