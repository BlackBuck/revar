#!/usr/bin/env python3
# Test file for --exclude-strings and --exclude-comments

def process(user_id):
    # user_id is validated here
    label = "user_id should not match inside strings"
    template = f"Processing user_id: {user_id}"  # user_id in comment
    return user_id * 2
