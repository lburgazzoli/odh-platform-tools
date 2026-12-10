/*
Copyright 2026 Luca Burgazzoli

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package errors

import stderrors "errors"

// ErrInvalidTestOptions identifies invalid module test invocation options.
var ErrInvalidTestOptions = stderrors.New("invalid module test options")

// ErrTestFixture identifies an unreadable or invalid test instance fixture.
var ErrTestFixture = stderrors.New("invalid module test instance fixture")

// ErrTestOwnership identifies a failure to establish or preserve exclusive
// ownership of a test-created module instance.
var ErrTestOwnership = stderrors.New("module test instance ownership failure")

// ErrTestRuntime identifies a TCK execution or cleanup failure.
var ErrTestRuntime = stderrors.New("module test execution failed")
