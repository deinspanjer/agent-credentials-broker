# Set up Keeper Commander

Keeper Commander unlocks the isle on this Mac in one step, with its own saved login.

1. Install Keeper Commander.

   ```
   brew install keeper-commander
   ```

2. Log in once.

   ```
   keeper shell
   ```

3. At the My Vault prompt, register this Mac so that it stays logged in.

   ```
   this-device register
   ```

4. On a Mac with Touch ID, let Commander use it.

   ```
   biometric register --name "Mac Touch ID"
   ```

[Keeper Commander installation and setup](https://docs.keeper.io/en/keeperpam/commander-cli/commander-installation-setup)
