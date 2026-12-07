import { act, render, screen } from '@testing-library/react';
import { useUserKey } from './user';
import { lateStore, WithStore } from './testUser';

const Show = () => <p>{`key:${useUserKey() ?? 'none'}`}</p>;

describe('who is signed in, as the console says', () => {
  it('is the uid, else the user name, else nobody', () => {
    for (const [user, want] of [
      [{ uid: 'u1', username: 'alice' }, 'u1'],
      [{ username: 'alice' }, 'alice'],
      [{ uid: '', username: 'alice' }, 'alice'],
      [{}, 'none'],
      [undefined, 'none'],
    ] as const) {
      const { store } = lateStore(user);
      const view = render(
        <WithStore store={store}>
          <Show />
        </WithStore>,
      );
      expect(screen.getByText(`key:${want}`)).toBeInTheDocument();
      view.unmount();
    }
  });

  it('is nobody outside the console, where there is no store', () => {
    render(<Show />);
    expect(screen.getByText('key:none')).toBeInTheDocument();
  });

  it('follows the store when the console fills the user after the first render', () => {
    const { store, set } = lateStore();
    render(
      <WithStore store={store}>
        <Show />
      </WithStore>,
    );
    expect(screen.getByText('key:none')).toBeInTheDocument();
    act(() => set({ uid: 'late-1' }));
    expect(screen.getByText('key:late-1')).toBeInTheDocument();
    act(() => set({ uid: 'late-2' }));
    expect(screen.getByText('key:late-2')).toBeInTheDocument();
  });

  it('stops listening when the page goes', () => {
    const { store, set } = lateStore();
    const spy = jest.spyOn(console, 'error').mockImplementation(() => undefined);
    const view = render(
      <WithStore store={store}>
        <Show />
      </WithStore>,
    );
    view.unmount();
    act(() => set({ uid: 'x' }));
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });
});
