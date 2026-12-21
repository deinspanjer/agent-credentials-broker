# Visual review checklist

Review each new or changed screen state at its real size. Include the result of each action, a scrolled view with the result visible, and any failure or empty state the change affects. Use fixtures for images attached to a PR.

- Each message appears once across adjacent regions.
- Sticky and floating elements leave content and headings unobstructed while scrolling.
- The last action's result is visible without scrolling. Main content comes before secondary lists.
- Counts and lists group equivalent items and use the user's words. Internal kinds and placeholders stay out of summaries.
- Text matches the user's situation. For example, say “Open the token page” when the user may never have visited it.
- Titles and labels appear once where they identify the same thing.

Fix each finding, render the affected states again, and attach the final images to the PR before the owner demo.
