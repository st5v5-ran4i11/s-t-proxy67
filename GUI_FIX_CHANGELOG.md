# GUI fixes — v6.0.1

- Fixed the indeterminate progress sweep so the indicator traverses the full track continuously; it is hidden while paused or terminal.
- GUI distinguishes waiting stages from active stages and does not animate a stage before it starts.
- Progress snapshots expose processed, successful, and forwarded/alive counts. Deep Check records successful live outputs; Ranking and Writing now report their own counts.
- Deduplicated the merged existing-pool and fresh TCP stream before Deep Check to avoid duplicate checks/counts for the same node.
- Replaced separate Pause/Resume controls with one stateful Start/Pause/Continue button.
- Added the bottom “ЗАВЕРШИТЬ И ЗАКРЫТЬ” button, visible only after successful completion; it stops the controller and terminates the webview.
- GUI restores the top button to Start after completion and on error, and reflects pause state in the progress UI.
