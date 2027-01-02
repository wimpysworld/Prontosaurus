![A dinosaur taps Film night on a Pronto. The lights dim, the projector starts and the film plays.](https://raw.githubusercontent.com/wimpysworld/Prontosaurus/main/pages/one-touch-cinema.svg)

Make one **Film night** button run the actions of three existing buttons. Start with a copy of a Classic `.ccf` file. This example assumes you have buttons to dim the lights, switch on the projector and start playback. Use your own button names.

1. In the tree, select the panel where you want **Film night**. Choose **Insert › Button**.
2. In the properties, set **Label** to `Film night` and press <kbd>Enter</kbd>.
3. Under **Actions**, choose **Add action › Press a button**. Choose the device, panel and button that dims the lights.
4. Add another **Press a button** action for the projector. Choose **On** rather than a power toggle so you do not switch off a projector that is already on.
5. Choose **Add action › Wait**. In **Time**, enter the number of seconds your projector needs to warm up. Press <kbd>Enter</kbd>.
6. Add a final **Press a button** action for **Play** on your player.

Choose **View › Preview** and click **Film night**. Check **Steps** for the lighting command, projector command, wait and playback command, in that order. The preview sends nothing. Press <kbd>Esc</kbd> to return to the editor.
