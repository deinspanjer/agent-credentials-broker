# Design

Keep every original argument as a candidate for the existing Git URL probe. If an argument could also contain an attached option value, add that value as a second candidate. `=` alone does not identify an option, so replacing the original value or trying to classify every Git subcommand would make the launch check disagree with Git.

Check literal URLs in both forms. Only candidates that match a configured rewrite prefix require Git's rewrite probe. Deduplicate and resolve them in the existing batch. Keep the fixed diagnostic and do not change the arguments passed to the requested command.
