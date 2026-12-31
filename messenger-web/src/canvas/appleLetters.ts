// A letter typed over lines chosen in a canvas on an iPhone or iPad: the
// lines go out first and the browser puts the letter in, which its Korean
// keyboard needs to go on with the syllable (appleLetterOverLines.ts).
import { linesGoBeforeLetter } from "@leafen/shared-web/appleLetterOverLines";
import { Extension } from "@tiptap/core";
import { Plugin, TextSelection } from "@tiptap/pm/state";

export const AppleLetters = Extension.create({
  name: "appleLetters",
  addProseMirrorPlugins: () => [new Plugin({ props: { handleDOMEvents: {
    keypress: (view, event) => {
      const { selection } = view.state;
      return selection instanceof TextSelection && !selection.$from.sameParent(selection.$to) && linesGoBeforeLetter(view, event);
    },
  } } })],
});
