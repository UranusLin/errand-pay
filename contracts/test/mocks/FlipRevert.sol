// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @notice Test double whose `poke` call reverts once `flip` has been called. Used by Go tests
/// to exercise revert decoding and receipt handling.
contract FlipRevert {
    bool public flipped;

    event Poked(address indexed caller);

    error Flipped();

    function flip() external {
        flipped = true;
    }

    function poke() external {
        if (flipped) revert Flipped();
        emit Poked(msg.sender);
    }
}
