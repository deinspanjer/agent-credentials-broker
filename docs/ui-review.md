# Visual review checklist

Review each new or changed screen state at its real size. Include the result of each action, a scrolled view with the result visible, and any failure or empty state the change affects. Use fixtures for images attached to a PR. Read every visible sentence as a first-time author and record findings about older text separately.

- Each message appears once across adjacent regions.
- Regions agree about the current state. If a status is from earlier, say when it applied and show what the page says now.
- Sticky and floating elements leave content and headings unobstructed while scrolling.
- The last action's result is visible without scrolling. Main content comes before secondary lists.
- Counts and lists group equivalent items and use the user's words. Each row says a result once. Internal kinds and placeholders stay out of summaries.
- Text matches the user's situation. For example, say “Open the token page” when the user may never have visited it. A page the user is passing through reads as part of the walk. Show repair advice when the author asks for it or there is evidence of a problem.
- A walk fixture uses routes as narrow as a real recipe's. Pages the author passes through stay off the routes.
- Every sentence tells the user a state, a result, or what to do. An instruction names the action, where to take it, and what to do next.
- Each region's title says what it is for. If a first-time author needs context, give it in one sentence at the start.
- Use one name for each thing across the regions. Avoid duplicate labels for the same thing. When different rows share a name, label each row with its job.

For a play, render the panel and the guide above the page together for each state. Walk at least one fixture from signed out to the form with different names for the draft title, provider, and site. Take a changed file in mid-play and check that every region still agrees.

Fix each finding, render the affected states again, and attach the final images to the PR before the owner demo.
