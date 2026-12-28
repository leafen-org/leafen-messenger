// A checklist's line. Its box checked, the caret goes to the end of that line: what is typed next goes on there, and
// the others see on it who checked it. The editor's own box only gives the editor the focus, wherever the caret was
// left — in a canvas not written in yet, in its title.
import { TaskItem } from "@tiptap/extension-list";
import { TextSelection } from "@tiptap/pm/state";

export const CheckLine = TaskItem.extend({
  addNodeView() {
    const own = this.parent!()!;
    return (props) => {
      const { editor, getPos } = props;
      const drawn = own(props);
      const line = drawn.dom as HTMLElement;
      // Heard on the way in, before the box's own: the check is made with the caret there already. A line within this
      // one is heard here too, and is not this one's.
      line.addEventListener("change", (event) => {
        if (!editor.isEditable || event.target !== line.querySelector(":scope > label > input")) return;
        const at = getPos();
        const words = at === undefined ? null : editor.state.doc.nodeAt(at)?.firstChild;
        if (at === undefined || !words) return;
        editor.view.dispatch(editor.state.tr.setSelection(TextSelection.create(editor.state.doc, at + 2 + words.content.size)));
      }, true);
      return drawn;
    };
  },
});
