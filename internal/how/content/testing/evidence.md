## Video evidence

Record only when the human asks for video evidence of a flow. Keep it in the task's `evidence` folder, which the biblio history and `lgrass how task close` leave out:

1. Create the folder: `mkdir -p biblio/scratchpad/<slug>/evidence`.
2. Before the flow, start the recording above with `--out biblio/scratchpad/<slug>/evidence/<name>.mp4`, with a name that says what the clip shows, such as `login-wrong-password.mp4`. An existing file is replaced only with `--confirm`.
3. After the flow, stop it with `record stop`. It prints where the file was saved and how long it is.
4. Name every file in your report.
