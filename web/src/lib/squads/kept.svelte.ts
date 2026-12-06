// Whether the Squads being looked at is kept as rules by a team the signed-in wallet is a member of: null while
// Mandate finds out. The Squads layout sets it; a page under it reads it to know whether the team bar is already drawn.
class Kept {
  address = $state('');
  is = $state<boolean | null>(null);
  set(address: string, is: boolean | null) {
    this.address = address;
    this.is = is;
  }
  of(address: string): boolean | null {
    return this.address === address ? this.is : null;
  }
}
export const kept = new Kept();
