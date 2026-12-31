package store

// stepBroughtWorkflows keeps of a bot brought over whether it was a
// workflow's where it came from: no workflow here is there to tell it by. Of
// those here already only one of another server like this one can be told, by
// the ID its messages are signed with; of any other the next import of what
// it wrote says it.
const stepBroughtWorkflows = `
ALTER TABLE users ADD COLUMN workflow INTEGER NOT NULL DEFAULT 0 CHECK (workflow IN (0, 1));
UPDATE users SET workflow = 1 WHERE kind = 'bot' AND tomb_name IS NOT NULL
	AND EXISTS (SELECT 1 FROM messages WHERE messages.user = users.pk AND messages.bot GLOB 'Wf*');
`
