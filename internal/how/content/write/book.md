# Writing to the books

`biblio/books/` holds the project's settled knowledge. A book is a folder and a chapter is a file inside it. `biblio/books/toc.md` lists every book on one line with its tags. Read it before you change anything here, because every change below starts from where a subject already lives.

## Where a chapter goes

Prefer the earlier option:

1. **An existing chapter covers the subject.** Correct or extend it in place.
2. **A book's tags cover the subject.** Add a chapter to that book.
3. **No book's tags fit.** Start a new book: create its folder with this first chapter in it and add its toc line in the same change, so no book is ever empty.
4. **Split.** If the new chapter needs tags the book's other chapters do not share, or the book now holds two subjects a reader would look for separately, move those chapters into a new book and give each book its own toc line and tags.

Never start a one-chapter book for a subject an existing book already covers.

## Changing a book

- **Merge** two books a reader would look for as one subject: move the chapters into one folder, rename a chapter whose name now clashes, join the tags on one toc line and remove the other book's line.
- **Rename** a book or a chapter whose name no longer says what it holds: move the folder or file, rewrite the book's toc line in the same change when the book is renamed, and update every file under `biblio/` that names it. `biblio/` is gitignored, so search it directly rather than through tools that skip ignored files.
- **Retag** a toc line when a reader using the project's own terms would not find the book through it: add the missing terms and drop any tag none of its chapters covers anymore.
- **Obsolete.** A book whose design was replaced keeps its folder, and its toc line gets a one-sentence `warning:` naming what to read instead.
