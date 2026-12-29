CREATE INDEX IF NOT EXISTS cairn_memory_history_deleted_id ON cairn_memory_history(id, deleted) WHERE deleted > 0;
CREATE INDEX IF NOT EXISTS cairn_note_baselines_id ON cairn_note_baselines(id);
