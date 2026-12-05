// One read for a screen: its data, whether it is still loading, and the server's sentence if it failed.
import { ApiError } from '$lib/api';

export class Resource<T> {
  data = $state<T | null>(null);
  loading = $state(true);
  error = $state('');
  constructor(private fetcher: () => Promise<T>) {
    this.reload();
  }
  async reload() {
    this.loading = true;
    try {
      this.data = await this.fetcher();
      this.error = '';
    } catch (e) {
      this.error = e instanceof ApiError ? e.sentence : 'Mandate could not be reached. Try again in a minute.';
    } finally {
      this.loading = false;
    }
  }
}
