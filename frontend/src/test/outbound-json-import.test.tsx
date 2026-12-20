import { describe, expect, it, vi } from 'vitest';
import { act, fireEvent, screen } from '@testing-library/react';
import { EditorView } from '@codemirror/view';

import OutboundFormModal from '@/pages/xray/outbounds/OutboundFormModal';
import { renderWithProviders } from './test-utils';

function openEditor() {
  const onConfirm = vi.fn();
  renderWithProviders(
    <OutboundFormModal
      open
      outbound={{ protocol: 'freedom', tag: 'keep' }}
      existingTags={[]}
      onClose={() => {}}
      onConfirm={onConfirm}
    />,
  );
  fireEvent.click(screen.getByRole('tab', { name: 'JSON' }));
  return onConfirm;
}

function editor() {
  return EditorView.findFromDOM(document.querySelector<HTMLElement>('.cm-editor')!)!;
}

async function paste(value: unknown) {
  const view = editor();
  const text = JSON.stringify(value);
  await act(async () => {
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } });
  });
  return text;
}

async function save() {
  await act(async () => {
    fireEvent.click(document.querySelector('.ant-modal-footer .ant-btn-primary')!);
  });
}

describe('OutboundFormModal JSON import', () => {
  it('rejects explicit unsupported protocols and keeps the editor contents until repaired', async () => {
    const onConfirm = openEditor();
    const text = await paste({ protocol: 'naive', tag: 'bad' });
    await save();
    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('tab', { name: 'Basics' }));
    expect(screen.getByRole('tab', { name: 'JSON' }).getAttribute('aria-selected')).toBe('true');
    expect(editor().state.doc.toString()).toBe(text);
    await paste({ protocol: 'Freedom', tag: 'keep' });
    await save();
    expect(onConfirm).toHaveBeenCalledWith(
      expect.objectContaining({ protocol: 'freedom', tag: 'keep' }),
    );
  });

  it('preserves the default when the JSON object omits protocol', async () => {
    const onConfirm = openEditor();
    await paste({ tag: 'default' });
    await save();
    expect(onConfirm).toHaveBeenCalledWith(
      expect.objectContaining({ protocol: 'vless', tag: 'default' }),
    );
  });

  it('rejects a sidecar link without replacing the current outbound', async () => {
    const onConfirm = openEditor();
    const original = editor().state.doc.toString();
    fireEvent.change(screen.getByLabelText('Link'), {
      target: { value: 'naive+https://user:pass@example.com:443#opaque' },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Import/ }));
    });
    expect(editor().state.doc.toString()).toBe(original);
    await save();
    expect(onConfirm).toHaveBeenCalledWith(
      expect.objectContaining({ protocol: 'freedom', tag: 'keep' }),
    );
  });
});
