package accountdb

import "log/slog"

func (YotoAccount) LogValue() slog.Value         { return slog.StringValue("[REDACTED]") }
func (ReadYotoAccountsRow) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }
func (SaveAccountParams) LogValue() slog.Value   { return slog.StringValue("[REDACTED]") }
