CREATE INDEX idx_operation_logs_user_created ON operation_logs(user_id, created_at DESC);
CREATE INDEX idx_activation_logs_user_created ON activation_logs(user_id, created_at DESC);
CREATE INDEX idx_balance_logs_user_created ON balance_logs(user_id, created_at DESC);
CREATE INDEX idx_unbind_logs_user_created ON unbind_logs(user_id, created_at DESC);
CREATE INDEX idx_compensation_records_user_created ON compensation_records(user_id, created_at DESC);
CREATE INDEX idx_sales_records_user_created ON sales_records(user_id, created_at DESC);
CREATE INDEX idx_script_error_user_created ON script_error_logs(user_id, created_at DESC);
