# Adding to the toolbox

1. **Check first.** Run `lgrass toolbox list`. When an item already does this job, improve it in place instead of adding another.
2. **Only reusable work.** Add a file only when work beyond this task will use or run it again; a file only this task needs stays in its task directory. Never put a credential, a password or a connection string in an item.
3. **Make the item.** Create `biblio/toolbox/<slug>/` with its files, or move a working file from your task directory into it, and verify or run it once at its path in the item. The slug names what the item does, in lowercase words joined by hyphens.
4. **Describe it.** Write `about.md` in the item, its first line `[tag,tag] One sentence on what the item is for.`, with tags as the tag rules below say. Anything after the first line is free, such as how to run it.
5. **When the toolbox is full,** a new item is refused. Remove an item no longer used, or merge it into one that covers the same job, then add.
