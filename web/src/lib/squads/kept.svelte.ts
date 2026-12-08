// Whether a team of the signed-in wallet keeps rules for the Squads in view. Null until Mandate knows.
// The Squads layout sets it. A page under the layout reads it to know if the team bar is already drawn.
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
