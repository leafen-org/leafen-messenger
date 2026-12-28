// What the box changes as one types: emoticons turned into emoji and smart
// quotes and symbols (환경설정 › 메시지 및 미디어 and › 고급).
import { emojiChar, emojiNamed, tonedChar, tonedName } from "./emoji";
import { choose, insertEmoji, kindOf, lineAt, selectBefore } from "./editing";
import { prefNow } from "./myPrefs";

// Emoticons turned into emoji as they are typed (환경설정 › 메시지 및 미디어,
// on as it comes): after a space, one standing on its own.
const EMOTICONS: Record<string, string> = {
  ":)": "slightly_smiling_face", ":-)": "slightly_smiling_face", ":D": "smile", ":-D": "smile", ";)": "wink", ";-)": "wink",
  ":(": "disappointed", ":-(": "disappointed", ":P": "stuck_out_tongue", ":-P": "stuck_out_tongue", ":o": "open_mouth", ":O": "open_mouth",
  "<3": "heart", ":'(": "cry", "8)": "sunglasses", ":|": "neutral_face",
};

function typedEmoticons(box: HTMLElement, input: InputEvent | undefined) {
  if (prefNow("emoticons_convert") === "false" || input?.inputType !== "insertText" || input.data !== " ") return;
  const selection = window.getSelection();
  const node = selection?.anchorNode;
  if (!node || node.nodeType !== Node.TEXT_NODE || !box.contains(node)) return;
  if (node.parentElement?.closest("code") || kindOf(lineAt(box)) === "pre") return;
  const before = (node.textContent ?? "").slice(0, selection!.anchorOffset);
  const typed = Object.keys(EMOTICONS).find((one) => before.endsWith(`${one} `) && (before.length === one.length + 1 || /\s/.test(before[before.length - one.length - 2]!)));
  const char = typed ? emojiChar(EMOTICONS[typed]!) : undefined;
  if (!typed || !char || !selectBefore(box, typed.length + 1)) return;
  insertEmoji(char, EMOTICONS[typed]!);
  document.execCommand("insertText", false, " ");
}

/** A skin tone typed right after an emoji in the box — ":wave:", an emoji by now, and ":skin-tone-4:" — put on it;
 * whether it was. */
export function toneTyped(box: HTMLElement): boolean {
  const selection = window.getSelection(), node = selection?.anchorNode;
  if (!(node instanceof Text) || !box.contains(node)) return false;
  const typed = /^\u200b?:skin-tone-([2-6]):$/.exec(node.data.slice(0, selection!.anchorOffset));
  // Nodes of nothing stand between them where words were parted.
  let face = node.previousSibling;
  while (face instanceof Text && !face.data) face = face.previousSibling;
  const emoji = typed && face instanceof HTMLElement && face.dataset.emoji ? emojiNamed(face.dataset.emoji) : undefined;
  if (!typed || !emoji || !tonedName(emoji, 2).includes("::")) return false;
  const whole = document.createRange(), tone = Number(typed[1]);
  whole.setStartBefore(face!);
  whole.setEnd(node, selection!.anchorOffset);
  choose(whole);
  insertEmoji(tonedChar(emoji, tone), tonedName(emoji, tone));
  return true;
}

/** Smart quotes and symbols as one types (환경설정 › 고급, on as it comes): "…" curled, -- a dash,
 * ... an ellipsis, -> and <- arrows — never in code. */
function smartTyping(box: HTMLElement, input: InputEvent | undefined) {
  if (prefNow("smart_quotes") === "false" || input?.inputType !== "insertText" || !input.data) return;
  const selection = window.getSelection();
  const node = selection?.anchorNode;
  if (!node || node.nodeType !== Node.TEXT_NODE || !box.contains(node)) return;
  if (node.parentElement?.closest("code") || kindOf(lineAt(box)) === "pre") return;
  const before = (node.textContent ?? "").slice(0, selection!.anchorOffset);
  const swaps: [string, string][] = [["--", "—"], ["...", "…"], ["->", "→"], ["<-", "←"]];
  for (const [typed, symbol] of swaps) {
    if (before.endsWith(typed) && selectBefore(box, typed.length)) return void document.execCommand("insertText", false, symbol);
  }
  if (input.data === '"' && before.endsWith('"') && selectBefore(box, 1)) {
    const opening = before.length === 1 || /[\s(\[{“]$/.test(before.slice(0, -1));
    document.execCommand("insertText", false, opening ? "“" : "”");
  }
}

/** Both, on what was just typed. */
export function asTyped(box: HTMLElement, input: InputEvent | undefined) {
  smartTyping(box, input);
  typedEmoticons(box, input);
}
